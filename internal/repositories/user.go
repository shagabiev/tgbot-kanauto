package repositories

import (
	"database/sql"

	"github.com/kanauto/tgbot/internal/models"
)

type UserRepository struct {
	db *DB
}

func NewUserRepository(db *DB) *UserRepository {
	return &UserRepository{db: db}
}

func (r *UserRepository) Create(user *models.User) error {
	query := `
		INSERT INTO users (telegram_id, username, department, position, registered_at)
		VALUES ($1, $2, $3, $4, $5)
		RETURNING id
	`
	err := r.db.QueryRow(query, user.TelegramID, user.Username, user.Department, user.Position, user.RegisteredAt).Scan(&user.ID)
	return err
}

func (r *UserRepository) GetByTelegramID(telegramID int64) (*models.User, error) {
	query := `
		SELECT id, telegram_id, username, department, position, registered_at
		FROM users
		WHERE telegram_id = $1
	`
	user := &models.User{}
	err := r.db.QueryRow(query, telegramID).Scan(
		&user.ID, &user.TelegramID, &user.Username, &user.Department, &user.Position, &user.RegisteredAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return user, err
}

func (r *UserRepository) GetByID(id int64) (*models.User, error) {
	query := `
		SELECT id, telegram_id, username, department, position, registered_at
		FROM users
		WHERE id = $1
	`
	user := &models.User{}
	err := r.db.QueryRow(query, id).Scan(
		&user.ID, &user.TelegramID, &user.Username, &user.Department, &user.Position, &user.RegisteredAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return user, err
}

func (r *UserRepository) ExistsByTelegramID(telegramID int64) (bool, error) {
	query := `SELECT 1 FROM users WHERE telegram_id = $1 LIMIT 1`
	var exists int
	err := r.db.QueryRow(query, telegramID).Scan(&exists)
	if err == sql.ErrNoRows {
		return false, nil
	}
	return err == nil, err
}

func (r *UserRepository) GetAllByDepartment(dept models.Department) ([]models.User, error) {
	query := `
		SELECT id, telegram_id, username, department, position, registered_at
		FROM users
		WHERE department = $1
		ORDER BY registered_at DESC
	`
	rows, err := r.db.Query(query, dept)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []models.User
	for rows.Next() {
		user := models.User{}
		err := rows.Scan(
			&user.ID, &user.TelegramID, &user.Username, &user.Department, &user.Position, &user.RegisteredAt,
		)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}
