package services

import (
	"database/sql"
	"errors"
	"time"

	"github.com/kanauto/tgbot/internal/models"
	"github.com/kanauto/tgbot/internal/repositories"
)

type RequestService struct {
	repo *repositories.RequestRepository
}

func NewRequestService(repo *repositories.RequestRepository) *RequestService {
	return &RequestService{repo: repo}
}

func (s *RequestService) CreateRequest(authorID int64, dept models.Department, text string, photoPath *string) (*models.Request, error) {
	// Only OP and PSO can create requests
	if dept != models.DeptOP && dept != models.DeptPSO {
		return nil, errors.New("only OP and PSO can create requests")
	}

	now := time.Now()
	req := &models.Request{
		AuthorID:   authorID,
		AuthorDept: dept,
		Text:       text,
		PhotoPath:  photoPath,
		Status:     models.StatusCreated,
		CreatedAt:  now,
		UpdatedAt:  now,
	}

	err := s.repo.Create(req)
	return req, err
}

func (s *RequestService) GetRequest(requestID int64) (*models.Request, error) {
	return s.repo.GetByID(requestID)
}

func (s *RequestService) GetUserRequests(userID int64) ([]models.Request, error) {
	return s.repo.GetByAuthor(userID)
}

func (s *RequestService) GetExecutorRequests(executorID int64) ([]models.Request, error) {
	return s.repo.GetByExecutor(executorID)
}

func (s *RequestService) GetActiveRequests() ([]models.Request, error) {
	return s.repo.GetActive()
}

func (s *RequestService) GetDepartmentRequests(dept models.Department) ([]models.Request, error) {
	return s.repo.GetByDepartment(dept)
}

func (s *RequestService) TakeInProgress(requestID int64, executorID int64) (*models.Request, error) {
	// Try to assign executor (this handles race condition)
	err := s.repo.AssignExecutor(requestID, executorID)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, errors.New("request already taken by another executor")
		}
		return nil, err
	}

	return s.repo.GetByID(requestID)
}

func (s *RequestService) CompleteRequest(requestID int64, resultPhotoPath *string) (*models.Request, error) {
	err := s.repo.Complete(requestID, resultPhotoPath)
	if err != nil {
		return nil, err
	}
	return s.repo.GetByID(requestID)
}

func (s *RequestService) CancelRequest(requestID int64) error {
	return s.repo.Cancel(requestID)
}

func (s *RequestService) CanUserCancelRequest(userID int64, requestID int64) (bool, error) {
	req, err := s.repo.GetByID(requestID)
	if err != nil || req == nil {
		return false, err
	}

	// Only author can cancel and only if status is created
	if req.AuthorID != userID || req.Status != models.StatusCreated {
		return false, nil
	}

	return true, nil
}

func (s *RequestService) CanUserCompleteRequest(userID int64, requestID int64) (bool, error) {
	req, err := s.repo.GetByID(requestID)
	if err != nil || req == nil {
		return false, err
	}

	// Only executor can complete and only if status is in_progress
	if req.ExecutorID == nil || *req.ExecutorID != userID || req.Status != models.StatusInProgress {
		return false, nil
	}

	return true, nil
}
func (s *RequestService) GetRequestDetail(requestID int64) (*models.RequestDetail, error) {
	return s.repo.GetByIDWithDetails(requestID)
}
