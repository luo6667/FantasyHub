package main

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/luo6667/fantasy-hub/server/internal/ai"
	"github.com/luo6667/fantasy-hub/server/internal/config"
	"github.com/luo6667/fantasy-hub/server/internal/mq"
	"github.com/luo6667/fantasy-hub/server/internal/repo"
	"github.com/luo6667/fantasy-hub/server/internal/scraper"
	"github.com/redis/go-redis/v9"
)

type dependencies struct {
	pool         *sql.DB
	repositories *repo.Repositories
	reservations repo.Reservations
	retriever    ai.HybridRetriever
	broker       *mq.RabbitMQ
	publisher    mq.Publisher
	etags        scraper.ETagCache
	close        func()
}

func buildDependencies(ctx context.Context, cfg config.Config, connected bool) (dependencies, error) {
	if !connected {
		repositories := repo.NewMemory()
		return dependencies{
			repositories: repositories, reservations: repo.NewMemoryReservations(time.Now),
			retriever: repo.MemoryKnowledgeRetriever{EmbeddingModel: cfg.AI.Embedding.Model, Repositories: repositories}, close: func() {},
		}, nil
	}
	openCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	db, pool, err := repo.OpenPostgres(openCtx, cfg.Postgres)
	if err != nil {
		return dependencies{}, err
	}
	cache := redis.NewClient(&redis.Options{
		Addr: cfg.Redis.Address, Password: cfg.Redis.Password, DB: cfg.Redis.DB,
		DialTimeout: 3 * time.Second, ReadTimeout: 3 * time.Second, WriteTimeout: 3 * time.Second,
	})
	if err := cache.Ping(openCtx).Err(); err != nil {
		_ = cache.Close()
		_ = pool.Close()
		return dependencies{}, errors.New("Redis is unavailable or rejected the connection")
	}
	broker, err := mq.Dial(cfg.RabbitMQURL)
	if err != nil {
		_ = cache.Close()
		_ = pool.Close()
		return dependencies{}, err
	}
	return dependencies{
		pool: pool, repositories: repo.NewPostgres(db), reservations: repo.RedisReservations{Client: cache},
		retriever: repo.PostgresKnowledgeRetriever{EmbeddingModel: cfg.AI.Embedding.Model, DB: db}, broker: broker, publisher: broker,
		etags: scraper.RedisETagCache{Client: cache},
		close: func() {
			_ = broker.Close()
			_ = cache.Close()
			_ = pool.Close()
		},
	}, nil
}
