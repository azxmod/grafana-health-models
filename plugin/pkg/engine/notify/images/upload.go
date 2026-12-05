package images

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/blob"
	"github.com/Azure/azure-sdk-for-go/sdk/storage/azblob/sas"
)

// LinkDays is how long the image link in a Teams message works (the storage account's lifecycle rule deletes
// the blobs after 365 days)
const LinkDays = 365

// Uploader stores a rendered image and links it (ImageStore).
type Uploader interface {
	// Upload links the image until expires (zero: LinkDays from now)
	Upload(ctx context.Context, name string, png []byte, expires time.Time) (string, error)
	// Link signs a read-only link to an uploaded image until expires; the records keep the name, not the link
	Link(name string, expires time.Time) (string, error)
}

// ImageStore uploads images to a private Blob container and links them with a read-only SAS URL, because
// Teams only shows images it can download.
type ImageStore struct {
	account, container string
	cred               *azblob.SharedKeyCredential
	client             *azblob.Client
}

// NewImageStore is the store of the storage account's container.
func NewImageStore(account, key, container string) (*ImageStore, error) {
	cred, err := azblob.NewSharedKeyCredential(account, key)
	if err != nil {
		return nil, err
	}
	client, err := azblob.NewClientWithSharedKeyCredential("https://"+account+".blob.core.windows.net/", cred, nil)
	if err != nil {
		return nil, err
	}
	return &ImageStore{account: account, container: container, cred: cred, client: client}, nil
}

// Upload stores the image and links it.
func (s *ImageStore) Upload(ctx context.Context, name string, png []byte, expires time.Time) (string, error) {
	if expires.IsZero() {
		expires = time.Now().AddDate(0, 0, LinkDays)
	}
	_, err := s.client.UploadBuffer(ctx, s.container, name, png, &azblob.UploadBufferOptions{
		HTTPHeaders: &blob.HTTPHeaders{BlobContentType: new("image/png")},
	})
	if err != nil {
		return "", err
	}
	return s.Link(name, expires)
}

// Link signs a read-only link to the blob until expires.
func (s *ImageStore) Link(name string, expires time.Time) (string, error) {
	q, err := sas.BlobSignatureValues{
		Protocol:      sas.ProtocolHTTPS,
		ExpiryTime:    expires.UTC(),
		Permissions:   (&sas.BlobPermissions{Read: true}).String(),
		ContainerName: s.container,
		BlobName:      name,
	}.SignWithSharedKey(s.cred)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("https://%s.blob.core.windows.net/%s/%s?%s", s.account, s.container,
		(&url.URL{Path: name}).EscapedPath(), q.Encode()), nil
}
