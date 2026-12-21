package user

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	domain "wood-learn/backend/internal/module/user"
	"wood-learn/backend/internal/pkg/response"
	"wood-learn/backend/internal/port"
)

type Service struct {
	repo  domain.Repository
	login port.WeChatLogin
	ttl   time.Duration
}

func NewService(repo domain.Repository, login port.WeChatLogin, ttl time.Duration) *Service {
	return &Service{repo: repo, login: login, ttl: ttl}
}

type LoginResult struct {
	UserID    string    `json:"userId"`
	Token     string    `json:"token"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Login 用微信登录凭证换取身份，签发会话令牌并保存令牌哈希。
func (s *Service) Login(ctx context.Context, code string) (*LoginResult, error) {
	code = strings.TrimSpace(code)
	if code == "" || len(code) > 512 {
		return nil, response.NewBizErrorWithDetail(response.ParamsError, "code 必须包含 1 至 512 个字节")
	}
	// 用微信验证提供的临时 token 向微信验证中心拿到用户认证信息
	identity, err := s.login.ExchangeCode(ctx, code)
	switch {
	case errors.Is(err, domain.ErrInvalidLoginCode):
		return nil, response.NewBizErrorWithDetail(response.NotLogin, "微信登录凭证无效或已使用")
	case errors.Is(err, domain.ErrLoginUnavailable):
		return nil, response.NewBizErrorWithDetail(response.Unavailable, "微信登录服务暂不可用")
	case err != nil:
		return nil, err
	}

	id, err := s.repo.FindOrCreateUser(ctx, identity)
	if err != nil {
		return nil, err
	}
	// 签发前端登录 token，并且哈希计算处理存入数据库（避免明文存进数据库中）
	var random [32]byte
	rand.Read(random[:])
	token := base64.RawURLEncoding.EncodeToString(random[:])
	expiresAt := time.Now().UTC().Truncate(time.Second).Add(s.ttl)
	if err := s.repo.CreateSession(ctx, id, tokenHash(token), expiresAt); err != nil {
		return nil, err
	}
	return &LoginResult{UserID: id, Token: token, ExpiresAt: expiresAt}, nil
}

// Authenticate 用令牌哈希查找未过期的会话，并返回会话所属用户。
func (s *Service) Authenticate(ctx context.Context, token string) (string, error) {
	if len(token) != base64.RawURLEncoding.EncodedLen(32) {
		return "", response.NewBizError(response.NotLogin)
	}
	id, err := s.repo.SessionUser(ctx, tokenHash(token), time.Now().UTC())
	if err != nil {
		return "", err
	}
	if id == "" {
		return "", response.NewBizError(response.NotLogin)
	}
	return id, nil
}

func (s *Service) Profile(ctx context.Context, id string) (domain.Profile, error) {
	return s.repo.Profile(ctx, id)
}

func (s *Service) UpdateProfile(ctx context.Context, id string, patch domain.ProfilePatch) (domain.Profile, error) {
	if patch.Nickname == nil && patch.AvatarURL == nil {
		return domain.Profile{}, response.NewBizErrorWithDetail(response.ParamsError, "至少提供 nickname 或 avatarUrl")
	}
	if patch.Nickname != nil {
		nickname := strings.TrimSpace(*patch.Nickname)
		if utf8.RuneCountInString(nickname) > 100 || strings.IndexFunc(nickname, unicode.IsControl) >= 0 {
			return domain.Profile{}, response.NewBizErrorWithDetail(response.ParamsError, "昵称最多 100 个字符，且不能包含控制字符")
		}
		patch.Nickname = &nickname
	}
	if patch.AvatarURL != nil {
		avatar := strings.TrimSpace(*patch.AvatarURL)
		if avatar != "" {
			addr, err := url.Parse(avatar)
			if err != nil || len(avatar) > 500 || addr.Hostname() == "" || addr.User != nil ||
				(addr.Scheme != "https" && addr.Scheme != "http") {
				return domain.Profile{}, response.NewBizErrorWithDetail(response.ParamsError, "头像必须是 HTTP 或 HTTPS 地址，且不超过 500 字节")
			}
		}
		patch.AvatarURL = &avatar
	}
	if err := s.repo.UpdateProfile(ctx, id, patch); err != nil {
		return domain.Profile{}, err
	}
	return s.repo.Profile(ctx, id)
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
