FROM python:3.12-slim
WORKDIR /app
RUN pip install --no-cache-dir numpy pandas scikit-learn torch joblib starlette uvicorn
COPY services/ml-irrigation/ /app/
EXPOSE 8005
CMD ["python3", "server.py"]
