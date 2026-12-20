package quiz

import (
	"errors"
	"fmt"
	"strings"
	domain "wood-learn/backend/internal/module/quiz"
)

func validFeedback(feedback *domain.Feedback) bool {
	if feedback == nil || blank(feedback.Summary) || len(feedback.Recommendations) == 0 {
		return false
	}
	for _, recommendation := range feedback.Recommendations {
		if blank(recommendation) {
			return false
		}
	}
	return true
}

func validateAndNormalizeQuiz(generated *domain.Quiz, request domain.Request) error {
	if generated == nil || blank(generated.Title) || blank(generated.Summary) || len(generated.Questions) != request.QuestionCount {
		return errors.New("model returned an incomplete quiz or wrong question count")
	}
	for i := range generated.Questions {
		question := &generated.Questions[i]
		if err := validateQuestion(*question, request.Difficulty); err != nil {
			return fmt.Errorf("question %d: %w", i+1, err)
		}
		question.ID = fmt.Sprintf("q%d", i+1)
	}
	return nil
}

func validateQuestion(question domain.GradedQuestion, difficulty domain.Level) error {
	if blank(question.Stem) || blank(question.Explanation) || blank(question.KnowledgePoint) ||
		!validDifficulty(question.Difficulty) || difficulty != "mixed" && question.Difficulty != difficulty {
		return errors.New("missing or invalid question details")
	}
	answerCount := len(question.CorrectOptionIDs)
	switch question.Type {
	case "single":
		if len(question.Options) != 4 || answerCount != 1 {
			return errors.New("single answer questions require four options and one correct answer")
		}
	case "multiple":
		if len(question.Options) != 4 || answerCount < 2 || answerCount >= len(question.Options) {
			return errors.New("multiple answer questions require four options and two or three correct answers")
		}
	case "judge":
		if len(question.Options) != 2 || answerCount != 1 {
			return errors.New("true/false questions require two options and one correct answer")
		}
	default:
		return errors.New("unknown question type")
	}
	options := make(map[string]bool, len(question.Options))
	for _, option := range question.Options {
		if blank(option.ID) || blank(option.Text) || options[option.ID] {
			return errors.New("empty or duplicate option")
		}
		options[option.ID] = true
	}
	for _, answer := range question.CorrectOptionIDs {
		if !options[answer] {
			return errors.New("correct answer references an unknown or duplicate option")
		}
		delete(options, answer)
	}
	return nil
}

func blank(value string) bool {
	return strings.TrimSpace(value) == ""
}
