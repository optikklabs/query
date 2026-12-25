package overview

import "fmt"

type Service struct {
	repo *Repository
}

func NewService(repo *Repository) *Service {
	return &Service{repo: repo}
}

func wrapLLMError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("llm %s: %w", operation, err)
}
