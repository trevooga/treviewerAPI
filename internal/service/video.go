package service

import (
	"fmt"
	"strings"
)

type VideoService struct {
	baseURL string
}

func NewVideoService(
	baseURL string,
) *VideoService {
	return &VideoService{
		baseURL: strings.TrimRight(baseURL, "/"),
	}
}

func (s *VideoService) GetPlayerURL(
	movieID int64,
) string {
	return fmt.Sprintf(
		"%s?id=%d",
		s.baseURL,
		movieID,
	)
}
