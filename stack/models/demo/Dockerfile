# The custom example model's metrics generator (generator.py, standard library only)
FROM python:3.14.5-alpine3.22
COPY generator.py /app/generator.py
USER nobody
EXPOSE 9188
CMD ["python3", "-u", "/app/generator.py"]
