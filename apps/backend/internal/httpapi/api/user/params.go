package user

type loginParams struct {
	Code string `json:"code"`
}

type updateProfileParams struct {
	Nickname  *string `json:"nickname"`
	AvatarURL *string `json:"avatarUrl"`
}
