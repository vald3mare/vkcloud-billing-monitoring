package billing

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func (r Report) ArchiveStem() (string, error) {
	date, err := time.Parse(dayLayout, r.Period.DateFrom)
	if err != nil {
		return "", err
	}
	switch {
	case r.Weekly:
		return "billing-weekly-" + date.Format(dayLayout), nil
	case r.Monthly:
		return "monthly-" + date.Format(monthLayout), nil
	default:
		return "billing-" + date.Format(monthLayout), nil
	}
}

func (r Report) CalendarStem() (string, error) {
	stem, err := r.ArchiveStem()
	if err != nil {
		return "", err
	}
	if r.Monthly {
		return "billing-" + stem, nil
	}
	return stem, nil
}

func CalendarDirectory(root string, weekly bool) string {
	frequency := "monthly"
	if weekly {
		frequency = "weekly"
	}
	return filepath.Join(root, "billing", frequency)
}

func (a *Archive) Revision(period Period, weekly bool) (string, error) {
	path, err := a.path(period, weekly)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%d-%d", info.ModTime().UnixNano(), info.Size()), nil
}

func (a *Archive) Read(period Period, weekly bool) (Report, error) {
	path, err := a.path(period, weekly)
	if err != nil {
		return Report{}, err
	}
	file, err := os.Open(path)
	if err != nil {
		return Report{}, err
	}
	defer file.Close()

	var report Report
	if err := json.NewDecoder(file).Decode(&report); err != nil {
		return Report{}, err
	}
	if report.ProjectPID != a.pid || report.Period != period || report.Weekly != weekly || report.Monthly == weekly {
		return Report{}, fmt.Errorf("billing archive %q does not match project and period", filepath.Base(path))
	}
	return report, nil
}

func (a *Archive) path(period Period, weekly bool) (string, error) {
	stem, err := (Report{Period: period, Monthly: !weekly, Weekly: weekly}).CalendarStem()
	if err != nil {
		return "", err
	}
	return filepath.Join(CalendarDirectory(a.directory, weekly), stem+".json"), nil
}
