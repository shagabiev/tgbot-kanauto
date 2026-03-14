package repositories

import (
	"database/sql"

	"github.com/kanauto/tgbot/internal/models"
)

type RequestRepository struct {
	db *DB
}

func NewRequestRepository(db *DB) *RequestRepository {
	return &RequestRepository{db: db}
}

func (r *RequestRepository) Create(req *models.Request) error {
	query := `
		INSERT INTO requests (author_id, author_dept, text, photo_path, status, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)
		RETURNING id
	`
	err := r.db.QueryRow(query, req.AuthorID, req.AuthorDept, req.Text, req.PhotoPath, req.Status, req.CreatedAt, req.UpdatedAt).Scan(&req.ID)
	return err
}

func (r *RequestRepository) GetByID(id int64) (*models.Request, error) {
	query := `
		SELECT id, author_id, author_dept, text, photo_path, status, executor_id, result_photo_path, created_at, updated_at
		FROM requests
		WHERE id = $1
	`
	req := &models.Request{}
	err := r.db.QueryRow(query, id).Scan(
		&req.ID, &req.AuthorID, &req.AuthorDept, &req.Text, &req.PhotoPath, &req.Status, &req.ExecutorID, &req.ResultPhotoPath, &req.CreatedAt, &req.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return req, err
}

func (r *RequestRepository) GetByAuthor(authorID int64) ([]models.Request, error) {
	query := `
		SELECT id, author_id, author_dept, text, photo_path, status, executor_id, result_photo_path, created_at, updated_at
		FROM requests
		WHERE author_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.db.Query(query, authorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []models.Request
	for rows.Next() {
		req := models.Request{}
		err := rows.Scan(
			&req.ID, &req.AuthorID, &req.AuthorDept, &req.Text, &req.PhotoPath, &req.Status, &req.ExecutorID, &req.ResultPhotoPath, &req.CreatedAt, &req.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}
	return requests, rows.Err()
}

func (r *RequestRepository) GetByExecutor(executorID int64) ([]models.Request, error) {
	query := `
		SELECT id, author_id, author_dept, text, photo_path, status, executor_id, result_photo_path, created_at, updated_at
		FROM requests
		WHERE executor_id = $1
		ORDER BY created_at DESC
	`
	rows, err := r.db.Query(query, executorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []models.Request
	for rows.Next() {
		req := models.Request{}
		err := rows.Scan(
			&req.ID, &req.AuthorID, &req.AuthorDept, &req.Text, &req.PhotoPath, &req.Status, &req.ExecutorID, &req.ResultPhotoPath, &req.CreatedAt, &req.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}
	return requests, rows.Err()
}

func (r *RequestRepository) GetActive() ([]models.Request, error) {
	query := `
		SELECT id, author_id, author_dept, text, photo_path, status, executor_id, result_photo_path, created_at, updated_at
		FROM requests
		WHERE status IN ('created', 'in_progress')
		ORDER BY created_at DESC
	`
	rows, err := r.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []models.Request
	for rows.Next() {
		req := models.Request{}
		err := rows.Scan(
			&req.ID, &req.AuthorID, &req.AuthorDept, &req.Text, &req.PhotoPath, &req.Status, &req.ExecutorID, &req.ResultPhotoPath, &req.CreatedAt, &req.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}
	return requests, rows.Err()
}

func (r *RequestRepository) GetByDepartment(dept models.Department) ([]models.Request, error) {
	query := `
		SELECT id, author_id, author_dept, text, photo_path, status, executor_id, result_photo_path, created_at, updated_at
		FROM requests
		WHERE author_dept = $1 AND status IN ('created', 'in_progress', 'done')
		ORDER BY created_at DESC
	`
	rows, err := r.db.Query(query, dept)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []models.Request
	for rows.Next() {
		req := models.Request{}
		err := rows.Scan(
			&req.ID, &req.AuthorID, &req.AuthorDept, &req.Text, &req.PhotoPath, &req.Status, &req.ExecutorID, &req.ResultPhotoPath, &req.CreatedAt, &req.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		requests = append(requests, req)
	}
	return requests, rows.Err()
}

func (r *RequestRepository) UpdateStatus(id int64, status models.RequestStatus) error {
	query := `UPDATE requests SET status = $1, updated_at = CURRENT_TIMESTAMP WHERE id = $2`
	_, err := r.db.Exec(query, status, id)
	return err
}

func (r *RequestRepository) AssignExecutor(requestID int64, executorID int64) error {
	query := `
		UPDATE requests 
		SET executor_id = $1, status = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $3 AND status = $4
	`
	result, err := r.db.Exec(query, executorID, models.StatusInProgress, requestID, models.StatusCreated)
	if err != nil {
		return err
	}

	// Check if row was actually updated (prevents race condition)
	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows // Request already taken by someone else
	}

	return nil
}

func (r *RequestRepository) Complete(requestID int64, resultPhotoPath *string) error {
	query := `
		UPDATE requests 
		SET status = $1, result_photo_path = $2, updated_at = CURRENT_TIMESTAMP
		WHERE id = $3
	`
	_, err := r.db.Exec(query, models.StatusDone, resultPhotoPath, requestID)
	return err
}

func (r *RequestRepository) Cancel(requestID int64) error {
	query := `
		UPDATE requests 
		SET status = $1, updated_at = CURRENT_TIMESTAMP
		WHERE id = $2 AND status = $3
	`
	result, err := r.db.Exec(query, models.StatusCanceled, requestID, models.StatusCreated)
	if err != nil {
		return err
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return sql.ErrNoRows
	}

	return nil
}
func (r *RequestRepository) GetByIDWithDetails(id int64) (*models.RequestDetail, error) {
	query := `
		SELECT 
			r.id, r.author_id, u_author.username, u_author.position, r.author_dept, 
			r.text, r.photo_path, r.status, r.executor_id, 
			u_exec.username, u_exec.position, r.result_photo_path, r.created_at, r.updated_at
		FROM requests r
		LEFT JOIN users u_author ON r.author_id = u_author.id
		LEFT JOIN users u_exec ON r.executor_id = u_exec.id
		WHERE r.id = $1
	`
	detail := &models.RequestDetail{}
	var executorUsername sql.NullString
	var executorPosition sql.NullString

	err := r.db.QueryRow(query, id).Scan(
		&detail.ID, &detail.AuthorID, &detail.AuthorUsername, &detail.AuthorPosition, &detail.AuthorDept,
		&detail.Text, &detail.PhotoPath, &detail.Status, &detail.ExecutorID,
		&executorUsername, &executorPosition, &detail.ResultPhotoPath, &detail.CreatedAt, &detail.UpdatedAt,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if executorUsername.Valid {
		detail.ExecutorUsername = &executorUsername.String
	}
	if executorPosition.Valid {
		pos := models.Position(executorPosition.String)
		detail.ExecutorPosition = &pos
	}

	return detail, nil
}
