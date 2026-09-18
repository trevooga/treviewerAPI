package client

import (
	"cinema-api/internal/config"
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

func NewPGPool(ctx context.Context, cfg config.DatabaseConfig) (*pgxpool.Pool, error) {
	connStr, err := GetConfig(cfg)
	if err == nil {
		pool, err := pgxpool.NewWithConfig(ctx, connStr)
		return pool, err
	} else {
		return nil, err
	}
}

func GetConfig(ConStr config.DatabaseConfig) (*pgxpool.Config, error) {
	pgxConf, err := pgxpool.ParseConfig("user=" + ConStr.User + " password=" + ConStr.Password + " host=" + ConStr.URL + " port=" + ConStr.Port + " dbname=" + ConStr.DB + " pool_min_conns=" + ConStr.MinPoolSize + " pool_max_conns=" + ConStr.MaxPoolSize)
	return pgxConf, err
}
