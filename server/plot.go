package main

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/viper"
)

const (
	GNUPLOT_CMDS = `
set terminal png truecolor enhanced size 1000,300 butt
set output 'high_freq.png'

set tics font 'small'
unset mxtics
unset mytics

set grid xtics linetype 0 linecolor rgb '#e0e0e0'
set grid ytics linetype 0 linecolor rgb '#e0e0e0'
set border linecolor rgb '#50c0f0'
set tics textcolor rgb '#000000'
set key outside

set autoscale xfixmin
set autoscale xfixmax

set xlabel "relative time in seconds" font "small"

plot 'plot_data' using 1:4 with filledcurve x1 title 'total paths' linecolor rgb '#000000' fillstyle transparent solid 0.2 noborder, \
	 '' using 1:3 with filledcurve x1 title 'current path' linecolor rgb '#f0f0f0' fillstyle transparent solid 0.5 noborder, \
	 '' using 1:5 with lines title 'pending paths' linecolor rgb '#0090ff' linewidth 3, \
	 '' using 1:6 with lines title 'pending favs' linecolor rgb '#c00080' linewidth 3, \
	 '' using 1:2 with lines title 'cycles done' linecolor rgb '#c000f0' linewidth 3

set terminal png truecolor enhanced size 1000,200 butt
set output 'low_freq.png'

plot 'plot_data' using 1:8 with filledcurve x1 title '' linecolor rgb '#c00080' fillstyle transparent solid 0.2 noborder, \
	 '' using 1:8 with lines title ' uniq crashes' linecolor rgb '#c00080' linewidth 3, \
	 '' using 1:9 with lines title 'uniq hangs' linecolor rgb '#c000f0' linewidth 3, \
	 '' using 1:10 with lines title 'levels' linecolor rgb '#0090ff' linewidth 3

set terminal png truecolor enhanced size 1000,200 butt
set output 'exec_speed.png'

plot 'plot_data' using 1:11 with filledcurve x1 title '' linecolor rgb '#0090ff' fillstyle transparent solid 0.2 noborder, \
	 '' using 1:11 with lines title '    execs/sec' linecolor rgb '#0090ff' linewidth 3 smooth bezier;`
)

type Plot struct {
	RelativeTime  int     `json:"relative_time"`
	CyclesDone    int     `json:"cycles_done"`
	CurPath       int     `json:"cur_path"`
	PathsTotal    int     `json:"paths_total"`
	PendingTotal  int     `json:"pending_total"`
	PendingFavs   int     `json:"pending_favs"`
	MapSize       int     `json:"map_size"`
	UniqueCrashes int     `json:"unique_crashes"`
	UniqueHangs   int     `json:"unique_hangs"`
	MaxDepth      string  `json:"max_depth"`
	ExecsPerSec   float64 `json:"execs_per_sec"`
}

var plotImages = [...]string{"exec_speed.png", "high_freq.png", "low_freq.png"}

func createPlots(ctx context.Context, dir string) error {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "gnuplot")
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(GNUPLOT_CMDS)
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("gnuplot: %w: %s", err, strings.TrimSpace(string(output)))
	}

	for _, img := range plotImages {
		file, err := os.Open(filepath.Join(dir, img))
		if err != nil {
			return err
		}
		_, err = png.Decode(file)
		file.Close()
		if err != nil {
			return fmt.Errorf("read generated %s: %w", img, err)
		}
	}

	return nil
}

var errPlotDataPending = errors.New("plot data is not yet available")

func plotRoot() string {
	return filepath.Join(viper.GetString("data.dir"), "plots")
}

func plotDirectory(jGUID, fuzzerID string) (string, error) {
	if !filepath.IsLocal(fuzzerID) || strings.ContainsAny(fuzzerID, "/\\") {
		return "", fmt.Errorf("invalid plot instance name %q", fuzzerID)
	}
	return filepath.Join(plotRoot(), jGUID, fuzzerID), nil
}

func collectPlots(jGUID string, fuzzerID string) ([]string, error) {
	dir, err := plotDirectory(jGUID, fuzzerID)
	if err != nil {
		return nil, err
	}

	var plots []string
	for _, img := range plotImages {
		info, err := os.Stat(filepath.Join(dir, img))
		if errors.Is(err, os.ErrNotExist) {
			return nil, errPlotDataPending
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() || info.Size() == 0 {
			return nil, errPlotDataPending
		}
		plots = append(plots, fmt.Sprintf("/plots/%s/%s/%s", jGUID, fuzzerID, img))
	}

	return plots, nil
}

func stagePlotData(jGUID string, fuzzerID string, data []byte) (string, error) {
	dirPath, err := plotDirectory(jGUID, fuzzerID)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(dirPath, os.ModePerm); err != nil {
		return "", err
	}

	staged, err := os.MkdirTemp(dirPath, ".refresh-")
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(staged, "plot_data"), data, 0600); err != nil {
		os.RemoveAll(staged)
		return "", err
	}

	return staged, nil
}

func publishPlots(staged string) error {
	dir := filepath.Dir(staged)
	files := append(plotImages[:], "plot_data")
	for _, name := range files {
		dest := filepath.Join(dir, name)
		info, err := os.Stat(dest)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("plot destination is not a regular file: %s", dest)
		}
	}
	for _, name := range files {
		if err := os.Rename(filepath.Join(staged, name), filepath.Join(dir, name)); err != nil {
			return err
		}
	}
	return nil
}
