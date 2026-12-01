package main

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
)

func read(dir string) ([]icon, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.svg"))
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no SVGs in %s (npm ci in plugin/ first)", dir)
	}
	sort.Strings(files)
	var out []icon
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSuffix(filepath.Base(f), ".svg")
		if skip[name] {
			continue
		}
		ic, err := parse(name, data)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", filepath.Base(f), err)
		}
		out = append(out, ic)
	}
	for name, path := range extras {
		if !slices.ContainsFunc(out, func(ic icon) bool { return ic.Name == name }) {
			out = append(out, icon{Name: name, Path: path})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// the attributes drawn on an element; the ones in ignored are dropped (they draw nothing); any other attribute, element
// or style property is an error naming the file, so a drawing the generator cannot reproduce is never silently changed
var keep = map[string]bool{
	"d": true, "fill": true, "stroke": true, "stroke-width": true, "stroke-linecap": true, "stroke-linejoin": true,
	"fill-rule": true, "clip-rule": true, "transform": true, "x": true, "y": true, "width": true, "height": true,
	"rx": true, "ry": true, "cx": true, "cy": true, "r": true,
}

var ignored = map[string]bool{"class": true, "id": true, "data-name": true, "xmlns": true}

// elements that are drawn or hold drawn elements; defs and style are read for their rules and left out
var shapeElements = map[string]bool{"path": true, "g": true, "rect": true, "circle": true, "ellipse": true}

// the svg's own attributes; fill (none or currentColor) is the only one that changes the drawing
var rootAttrs = map[string]bool{"xmlns": true, "viewBox": true, "fill": true, "width": true, "height": true, "version": true, "data-name": true, "preserveAspectRatio": true, "id": true}

type node struct {
	Name     string
	Attrs    map[string]string
	Children []*node
}

var cssRule = regexp.MustCompile(`\.([\w-]+)\s*\{([^}]*)\}`)

func parse(name string, data []byte) (icon, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var root *node
	var stack []*node
	styles := map[string]map[string]string{} // class -> properties, from a <style> element
	inStyle := false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return icon{}, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := &node{Name: t.Name.Local, Attrs: map[string]string{}}
			for _, a := range t.Attr {
				n.Attrs[a.Name.Local] = a.Value
			}
			if len(stack) > 0 {
				p := stack[len(stack)-1]
				p.Children = append(p.Children, n)
			} else {
				root = n
			}
			stack = append(stack, n)
			inStyle = n.Name == "style"
		case xml.EndElement:
			stack = stack[:len(stack)-1]
			inStyle = false
		case xml.CharData:
			if inStyle {
				for _, m := range cssRule.FindAllStringSubmatch(string(t), -1) {
					props := map[string]string{}
					for _, decl := range strings.Split(m[2], ";") {
						k, v, ok := strings.Cut(decl, ":")
						if ok {
							v = strings.TrimSpace(v)
							if v == "0px" {
								v = "0"
							}
							props[strings.TrimSpace(k)] = v
						}
					}
					styles[m[1]] = props
				}
			}
		}
	}
	if root == nil || root.Name != "svg" {
		return icon{}, fmt.Errorf("not an svg")
	}
	if err := validate(root, styles); err != nil {
		return icon{}, err
	}
	vb := root.Attrs["viewBox"]
	if vb == "" {
		return icon{}, fmt.Errorf("no viewBox")
	}
	// the svg's fill="none" applies to every shape that sets no fill (the panel draws with fill currentColor)
	noFill := root.Attrs["fill"] == "none"
	var shapes []*node
	for _, c := range root.Children {
		if c.Name != "defs" && c.Name != "style" {
			shapes = append(shapes, c)
		}
	}
	if vb == "0 0 24 24" && !noFill && len(shapes) == 1 && shapes[0].Name == "path" && plain(shapes[0]) {
		return icon{Name: name, Path: shapes[0].Attrs["d"]}, nil
	}
	var b strings.Builder
	for _, c := range shapes {
		render(&b, c, styles, noFill)
	}
	return icon{Name: name, ViewBox: vb, Markup: b.String()}, nil
}

// validate refuses what the generator does not reproduce: elements and attributes outside the allow-lists, a svg fill
// other than none or currentColor, and a style property that is not a drawing attribute.
func validate(root *node, styles map[string]map[string]string) error {
	for k, v := range root.Attrs {
		if !rootAttrs[k] {
			return fmt.Errorf("svg attribute %q is not handled", k)
		}
		if k == "fill" && v != "none" && v != "currentColor" {
			return fmt.Errorf("svg fill %q is not handled", v)
		}
	}
	for cls, props := range styles {
		for k := range props {
			if !keep[k] {
				return fmt.Errorf("style property %q of .%s is not handled", k, cls)
			}
		}
	}
	var walk func(n *node) error
	walk = func(n *node) error {
		switch {
		case n.Name == "defs" || n.Name == "style":
			return nil
		case !shapeElements[n.Name]:
			return fmt.Errorf("element <%s> is not handled", n.Name)
		}
		for k := range n.Attrs {
			if !keep[k] && !ignored[k] {
				return fmt.Errorf("attribute %q of <%s> is not handled", k, n.Name)
			}
		}
		for _, c := range n.Children {
			if err := walk(c); err != nil {
				return err
			}
		}
		return nil
	}
	for _, c := range root.Children {
		if err := walk(c); err != nil {
			return err
		}
	}
	return nil
}

// plain is a path with no attribute that changes how it is drawn.
func plain(n *node) bool {
	for k, v := range n.Attrs {
		if k == "class" || (keep[k] && k != "d" && !(k == "fill" && v == "currentColor")) {
			return false
		}
	}
	return n.Attrs["d"] != ""
}

func render(b *strings.Builder, n *node, styles map[string]map[string]string, noFill bool) {
	attrs := map[string]string{}
	for k, v := range n.Attrs {
		if keep[k] {
			attrs[k] = strings.Join(strings.Fields(v), " ")
		}
	}
	for _, cls := range strings.Fields(n.Attrs["class"]) {
		for k, v := range styles[cls] {
			if _, set := attrs[k]; !set {
				attrs[k] = v
			}
		}
	}
	if _, set := attrs["fill"]; !set && noFill {
		attrs["fill"] = "none"
	}
	keys := make([]string, 0, len(attrs))
	for k := range attrs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	b.WriteString("<" + n.Name)
	for _, k := range keys {
		fmt.Fprintf(b, ` %s="%s"`, k, html.EscapeString(attrs[k]))
	}
	if len(n.Children) == 0 {
		b.WriteString("/>")
		return
	}
	b.WriteString(">")
	_, groupFill := attrs["fill"] // a group's fill is its children's default
	for _, c := range n.Children {
		render(b, c, styles, noFill && !groupFill)
	}
	b.WriteString("</" + n.Name + ">")
}
