FROM gcr.io/distroless/static-debian12

# Set the working directory inside the container
WORKDIR /app

# Copy the pre-built binary into the Docker image
COPY app/app /app/app

# Copy the config.yaml into the Docker image
COPY envs/config.yaml /app/config.yaml

EXPOSE 8080

# Command to run the application
CMD ["./app"]