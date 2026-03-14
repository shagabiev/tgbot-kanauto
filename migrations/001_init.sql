-- Create users table
CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    telegram_id BIGINT NOT NULL UNIQUE,
    username VARCHAR(255) NOT NULL,
    department VARCHAR(50) NOT NULL,
    position VARCHAR(50) NOT NULL,
    registered_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Create requests table
CREATE TABLE IF NOT EXISTS requests (
    id BIGSERIAL PRIMARY KEY,
    author_id BIGINT NOT NULL REFERENCES users(id),
    author_dept VARCHAR(50) NOT NULL,
    text TEXT NOT NULL,
    photo_path VARCHAR(500),
    status VARCHAR(50) NOT NULL DEFAULT 'created',
    executor_id BIGINT REFERENCES users(id),
    result_photo_path VARCHAR(500),
    created_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP NOT NULL DEFAULT CURRENT_TIMESTAMP
);

-- Create indices for better query performance
CREATE INDEX IF NOT EXISTS idx_requests_author_id ON requests(author_id);
CREATE INDEX IF NOT EXISTS idx_requests_executor_id ON requests(executor_id);
CREATE INDEX IF NOT EXISTS idx_requests_status ON requests(status);
CREATE INDEX IF NOT EXISTS idx_requests_author_dept ON requests(author_dept);
CREATE INDEX IF NOT EXISTS idx_users_telegram_id ON users(telegram_id);
