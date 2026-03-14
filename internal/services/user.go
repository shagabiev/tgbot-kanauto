package services

import (
	"errors"
	"time"

	"github.com/kanauto/tgbot/internal/models"
	"github.com/kanauto/tgbot/internal/repositories"
)

type UserService struct {
	repo *repositories.UserRepository
}

func NewUserService(repo *repositories.UserRepository) *UserService {
	return &UserService{repo: repo}
}

func (s *UserService) Register(telegramID int64, username string, dept models.Department, pos models.Position) (*models.User, error) {
	// Check if user already registered
	exists, err := s.repo.ExistsByTelegramID(telegramID)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, errors.New("user already registered")
	}

	// Validate department and position combination
	if !isValidDepartmentPositionPair(dept, pos) {
		return nil, errors.New("invalid department and position combination")
	}

	user := &models.User{
		TelegramID:   telegramID,
		Username:     username,
		Department:   dept,
		Position:     pos,
		RegisteredAt: time.Now(),
	}

	err = s.repo.Create(user)
	return user, err
}

func (s *UserService) GetUser(telegramID int64) (*models.User, error) {
	return s.repo.GetByTelegramID(telegramID)
}

func (s *UserService) GetUserByID(id int64) (*models.User, error) {
	return s.repo.GetByID(id)
}

func (s *UserService) GetDepartmentUsers(dept models.Department) ([]models.User, error) {
	return s.repo.GetAllByDepartment(dept)
}

func isValidDepartmentPositionPair(dept models.Department, pos models.Position) bool {
	validPairs := map[models.Department][]models.Position{
		models.DeptOP:  {models.PosMOP, models.PosROП},
		models.DeptPSO: {models.PosMPSO, models.PosRPSO},
		models.DeptTO:  {models.PosTO, models.PosRTO},
	}

	validPositions, exists := validPairs[dept]
	if !exists {
		return false
	}

	for _, p := range validPositions {
		if p == pos {
			return true
		}
	}
	return false
}
