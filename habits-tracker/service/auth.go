package service

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"habits-tracker/repository"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"
)

type RegisterRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type AuthService interface {
	Register(ctx context.Context, req RegisterRequest) (string, error)
	Login(ctx context.Context, req RegisterRequest) (string, error)
}

type authService struct {
	userRepo repository.UserRepository
}

func NewAuthService(userRepo repository.UserRepository) AuthService {
	return &authService{userRepo: userRepo}
}

func JWTSecret() []byte {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "default-secret-key-change-in-production"
	}
	return []byte(secret)
}

func hashPassword(password string) (string, error) {
	bytes, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(bytes), err
}

func checkPassword(password, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

func generateToken(userID int64) (string, error) {
	claims := jwt.MapClaims{
		"user_id": userID,
		"exp":     time.Now().Add(24 * time.Hour).Unix(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(JWTSecret())
}

func (s *authService) Register(ctx context.Context, req RegisterRequest) (string, error) {
	email := strings.TrimSpace(req.Email)
	if email == "" || req.Password == "" {
		return "", fmt.Errorf("email и пароль обязательны")
	}
	if len(req.Password) < 8 {
		return "", fmt.Errorf("пароль минимум 8 символов")
	}

	hash, err := hashPassword(req.Password)
	if err != nil {
		return "", fmt.Errorf("ошибка хеширования пароля")
	}

	userID, err := s.userRepo.Create(ctx, email, hash)
	if err != nil {
		if strings.Contains(err.Error(), "unique") || strings.Contains(err.Error(), "23505") {
			return "", fmt.Errorf("пользователь с таким email уже существует")
		}
		return "", fmt.Errorf("ошибка создания пользователя")
	}

	return generateToken(userID)
}

func (s *authService) Login(ctx context.Context, req RegisterRequest) (string, error) {
	email := strings.TrimSpace(req.Email)
	user, err := s.userRepo.FindByEmail(ctx, email)
	if err != nil {
		return "", fmt.Errorf("ошибка сервера")
	}
	if user == nil || !checkPassword(req.Password, user.PasswordHash) {
		return "", fmt.Errorf("неверный email или пароль")
	}
	return generateToken(user.ID)
}
