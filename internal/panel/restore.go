package panel

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Restore is offline and refuses to replace an existing directory. The key
// stays external. Callers should start the restored instance with -key-file.
func Restore(source, keyFile, destination string, keep bool) error {
	if keyFile == "" || destination == "" {
		return errors.New("请使用 -key-file 指定原始密钥，-data 指定尚不存在的新目录")
	}
	if _, err := os.Stat(keyFile); err != nil {
		return err
	}
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	if err = os.Mkdir(destination, 0700); err != nil {
		return fmt.Errorf("恢复目录必须为新目录，不能覆盖原目录。%w", err)
	}
	done := false
	defer func() {
		if !done {
			os.RemoveAll(destination)
		}
	}()
	f, err := os.OpenFile(filepath.Join(destination, "nodehub.db"), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	size, copyErr := io.Copy(f, file)
	if e := errors.Join(copyErr, f.Sync(), f.Close()); e != nil {
		return e
	}
	if size == 0 {
		return errors.New("备份为空")
	}
	st, err := NewStore(Options{Dir: destination, KeyFile: keyFile})
	if err != nil {
		return err
	}
	defer func() {
		if st.db != nil {
			st.Close()
		}
	}()
	if st.data.Password == "" {
		return errors.New("未找到已初始化的备份")
	}
	var check string
	if err = st.db.QueryRow("PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
		return errors.New("数据库一致性检查失败")
	}
	for _, r := range st.data.Releases {
		if _, e := st.snapshot(st.db, r.SubID, r.Version); e != nil {
			return fmt.Errorf("版本恢复失败。%w", e)
		}
	}
	err = st.write(st.data.Rev, func(d *Data, tx *sql.Tx) error {
		d.Probes = nil
		if _, e := tx.Exec("DELETE FROM probe_samples"); e != nil {
			return e
		}
		if keep {
			d.event("恢复备份", "已保留订阅用户和原设备授权，探针需重新接入")
		} else {
			for i := range d.Devices {
				d.Devices[i].Revoked = true
				d.Devices[i].Digest = ""
			}
			for i := range d.Users {
				d.Users[i].Disabled = true
			}
			d.event("恢复备份", "已撤销全部旧链接，停用订阅用户，探针需重新接入")
		}
		return nil
	})
	if err != nil {
		return err
	}
	if err = st.Close(); err != nil {
		return err
	}
	st.db = nil
	done = true
	fmt.Println("恢复完成，请使用新的数据目录和原始 -key-file 启动。探针需要重新接入。")
	if keep {
		fmt.Println("已保留备份时的订阅用户状态和设备授权。")
	} else {
		fmt.Println("已停用订阅用户并撤销旧设备链接。请在用户与访问中核对权限。")
	}
	return nil
}
