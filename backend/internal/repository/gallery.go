package repository

import (
	"context"
	"github.com/tkachevamaria/petmatch/backend/internal/model"
)

func (r *AccountRepository) Gallery(ctx context.Context, id int) ([]model.GalleryPhoto, error) {
	rows, err := r.db.QueryContext(ctx, `SELECT id,url FROM account_photos WHERE account_id=? AND kind='gallery' ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	photos := []model.GalleryPhoto{}
	for rows.Next() {
		var p model.GalleryPhoto
		if err = rows.Scan(&p.ID, &p.URL); err != nil {
			return nil, err
		}
		photos = append(photos, p)
	}
	return photos, rows.Err()
}

func (r *AccountRepository) AddGalleryPhoto(ctx context.Context, id int, url string, limit int) (int, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var n int
	if err = tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM account_photos WHERE account_id=? AND kind='gallery'`, id).Scan(&n); err != nil {
		return 0, err
	}
	// A simultaneous upload may have used the last slot while the file was saved.
	if n >= limit {
		return 0, nil
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO account_photos(account_id,url,is_main,kind) VALUES(?,?,0,'gallery')`, id, url)
	if err != nil {
		return 0, err
	}
	photoID, err := result.LastInsertId()
	if err != nil {
		return 0, err
	}
	return int(photoID), tx.Commit()
}

func (r *AccountRepository) RemoveGalleryPhoto(ctx context.Context, id, photoID int) (bool, error) {
	// Retain a tombstone so deleted demo photos do not reappear after restart.
	result, err := r.db.ExecContext(ctx, `UPDATE account_photos SET kind='removed_gallery' WHERE id=? AND account_id=? AND kind='gallery'`, photoID, id)
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}
