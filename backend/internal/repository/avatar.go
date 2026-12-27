package repository

import "context"

func (r *AccountRepository) ReplaceAvatar(ctx context.Context, id int, url string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `UPDATE account_photos SET is_main=0 WHERE account_id=? AND kind='avatar'`, id); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, `INSERT INTO account_photos(account_id,url,is_main) VALUES(?,?,1)`, id, url); err != nil {
		return err
	}
	return tx.Commit()
}
