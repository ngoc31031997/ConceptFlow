package application

import (
	"context"

	"authoring/internal/domain"
)

// PromptActivePort is the one read a step needs from the prompt library: the
// role's active prompt.
type PromptActivePort interface {
	GetActive(ctx context.Context, role domain.PromptRole) (domain.Prompt, error)
}
