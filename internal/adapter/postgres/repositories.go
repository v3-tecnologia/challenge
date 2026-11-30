package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"

	"telemetry/internal/domain"
)

type GyroRepo struct{ db *DB }
type GPSRepo struct{ db *DB }
type PhotoRepo struct{ db *DB }

func (d *DB) Gyroscope() *GyroRepo { return &GyroRepo{d} }
func (d *DB) GPS() *GPSRepo        { return &GPSRepo{d} }
func (d *DB) Photo() *PhotoRepo    { return &PhotoRepo{d} }

func (d *DB) upsert(ctx context.Context, table, columns string, args ...any) (int64, error) {
	placeholders := make([]string, len(args))
	for i := range args {
		placeholders[i] = "$" + strconv.Itoa(i+1)
	}
	query := fmt.Sprintf(`INSERT INTO %s (%s) VALUES (%s)
		ON CONFLICT (device_id, collected_at) DO UPDATE SET device_id = EXCLUDED.device_id RETURNING id`,
		table, columns, strings.Join(placeholders, ","))
	var id int64
	err := d.pool.QueryRow(ctx, query, args...).Scan(&id)
	return id, err
}

func query[T any](ctx context.Context, d *DB, table, columns string, f domain.Filter, scan func(pgx.Row) (T, error)) ([]T, error) {
	var conds []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		conds = append(conds, fmt.Sprintf(cond, len(args)))
	}
	if f.DeviceID != "" {
		add("device_id = $%d", f.DeviceID)
	}
	if f.From != nil {
		add("collected_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("collected_at <= $%d", *f.To)
	}
	sql := "SELECT " + columns + " FROM " + table
	if len(conds) > 0 {
		sql += " WHERE " + strings.Join(conds, " AND ")
	}
	args = append(args, f.Limit)
	sql += fmt.Sprintf(" ORDER BY collected_at DESC, id DESC LIMIT $%d", len(args))

	rows, err := d.pool.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (T, error) { return scan(row) })
}

const gyroColumns = "id, device_id, x, y, z, collected_at"

func scanGyro(r pgx.Row) (g domain.Gyroscope, err error) {
	err = r.Scan(&g.ID, &g.DeviceID, &g.X, &g.Y, &g.Z, &g.Timestamp)
	return
}

func (r *GyroRepo) Save(ctx context.Context, g *domain.Gyroscope) (err error) {
	g.ID, err = r.db.upsert(ctx, "gyroscope", "device_id,x,y,z,collected_at", g.DeviceID, g.X, g.Y, g.Z, g.Timestamp)
	return
}

func (r *GyroRepo) List(ctx context.Context, f domain.Filter) ([]domain.Gyroscope, error) {
	return query(ctx, r.db, "gyroscope", gyroColumns, f, scanGyro)
}

const gpsColumns = "id, device_id, latitude, longitude, collected_at"

func scanGPS(r pgx.Row) (g domain.GPS, err error) {
	err = r.Scan(&g.ID, &g.DeviceID, &g.Latitude, &g.Longitude, &g.Timestamp)
	return
}

func (r *GPSRepo) Save(ctx context.Context, g *domain.GPS) (err error) {
	g.ID, err = r.db.upsert(ctx, "gps", "device_id,latitude,longitude,collected_at", g.DeviceID, g.Latitude, g.Longitude, g.Timestamp)
	return
}

func (r *GPSRepo) List(ctx context.Context, f domain.Filter) ([]domain.GPS, error) {
	return query(ctx, r.db, "gps", gpsColumns, f, scanGPS)
}

const photoColumns = `id, device_id, storage_key, content_type, size_bytes, collected_at,
	analysis_status, recognized, similarity, matched_photo_id`

func scanPhoto(r pgx.Row) (p domain.Photo, err error) {
	var status string
	err = r.Scan(&p.ID, &p.DeviceID, &p.StorageKey, &p.ContentType, &p.Size, &p.Timestamp,
		&status, &p.Analysis.Recognized, &p.Analysis.Similarity, &p.Analysis.MatchedPhotoID)
	p.Analysis.Status = domain.AnalysisStatus(status)
	return
}

func (r *PhotoRepo) Save(ctx context.Context, p *domain.Photo) (err error) {
	p.ID, err = r.db.upsert(ctx, "photo", "device_id,storage_key,content_type,size_bytes,collected_at",
		p.DeviceID, p.StorageKey, p.ContentType, p.Size, p.Timestamp)
	return
}

func (r *PhotoRepo) List(ctx context.Context, f domain.Filter) ([]domain.Photo, error) {
	return query(ctx, r.db, "photo", photoColumns, f, scanPhoto)
}

func (r *PhotoRepo) FindByID(ctx context.Context, id int64) (*domain.Photo, error) {
	p, err := scanPhoto(r.db.pool.QueryRow(ctx, "SELECT "+photoColumns+" FROM photo WHERE id = $1", id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, domain.ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *PhotoRepo) SaveAnalysis(ctx context.Context, id int64, a domain.PhotoAnalysis) error {
	tag, err := r.db.pool.Exec(ctx,
		`UPDATE photo SET analysis_status=$2, recognized=$3, similarity=$4, matched_photo_id=$5 WHERE id=$1`,
		id, string(a.Status), a.Recognized, a.Similarity, a.MatchedPhotoID)
	if err == nil && tag.RowsAffected() == 0 {
		return domain.ErrNotFound
	}
	return err
}
