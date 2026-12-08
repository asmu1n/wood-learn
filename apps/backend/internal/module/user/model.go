package user

type WeChatIdentity struct {
	AppID  string
	OpenID string
}

type Profile struct {
	ID              string `json:"id"`
	Nickname        string `json:"nickname"`
	AvatarURL       string `json:"avatarUrl"`
	AverageAccuracy int    `json:"averageAccuracy"`
	TotalXP         int    `json:"totalXp"`
	SubmissionCount int    `json:"submissionCount"`
	CorrectCount    int    `json:"correctCount"`
	QuestionCount   int    `json:"questionCount"`
}

type ProfilePatch struct {
	Nickname  *string `json:"nickname"`
	AvatarURL *string `json:"avatarUrl"`
}
