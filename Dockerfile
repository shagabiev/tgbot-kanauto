FROM golang:1.21-alpine

WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN go build -o bot .

ENV DATABASE_URL=postgresql://postgres@tgbot-postgres:5432/tgbot?sslmode=disable
ENV LOG_LEVEL=info

CMD ["./bot"]
