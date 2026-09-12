package model

// MovieVideo содержит информацию,
// необходимую клиенту для воспроизведения фильма.
type MovieVideo struct {
	MovieID int64 `json:"movie_id"`

	PlayerURL string `json:"player_url"`
}
