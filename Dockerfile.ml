FROM python:3.12-slim
WORKDIR /app
COPY services/ml-irrigation/requirements.txt ./requirements.txt
RUN pip install --no-cache-dir -r requirements.txt
COPY services/ml-irrigation/ /app/
EXPOSE 8005
CMD ["python3", "server.py"]
