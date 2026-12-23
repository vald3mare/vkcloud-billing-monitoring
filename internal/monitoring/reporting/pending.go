package reporting

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (j *UsageJob) pendingPeriod(now time.Time, scheduled []usagePeriod) (*usagePeriod, error) {
	var pending *usagePeriod
	oldest := now.Add(-24 * time.Hour)
	for _, plan := range scheduled {
		directory, layout, prefix := "monthly", "2006-01", "vm-load-monthly-"
		if plan.weekly {
			directory, layout, prefix = "weekly", time.DateOnly, "vm-load-weekly-"
		}
		dir := filepath.Join(j.computeDir, directory)
		files, err := os.ReadDir(dir)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return pending, err
		}
		for _, file := range files {
			name := file.Name()
			if file.IsDir() || !strings.HasPrefix(name, prefix) || !strings.HasSuffix(name, ".json") {
				continue
			}
			value := strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".json")
			start, err := time.ParseInLocation(layout, value, j.location)
			if err != nil || !start.Before(plan.start) {
				continue
			}
			info, err := file.Info()
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return pending, err
			}
			if info.ModTime().After(oldest) {
				continue
			}
			partial, err := partialReport(filepath.Join(dir, name))
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return pending, err
			}
			if partial {
				end := start.AddDate(0, 1, 0)
				if plan.weekly {
					end = start.AddDate(0, 0, 7)
				}
				period := newUsagePeriod(start, end, plan.weekly)
				pending, oldest = &period, info.ModTime()
			}
		}
	}
	return pending, nil
}

func partialReport(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	if _, err := decoder.Token(); err != nil {
		return false, err
	}
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return false, err
		}
		switch key {
		case "status":
			var status string
			err := decoder.Decode(&status)
			return status == "partial", err
		case "vms":
			return false, nil
		}
		var skip json.RawMessage
		if err := decoder.Decode(&skip); err != nil {
			return false, err
		}
	}
	return false, io.ErrUnexpectedEOF
}
