package cli

import (
	"fmt"
	"io"
	"sort"
	"text/tabwriter"

	"mdl/internal/core"
)

func printFormats(out io.Writer, info *core.MediaInfo) error {
	formats := append([]core.Format(nil), info.Formats...)
	sort.SliceStable(formats, func(i, j int) bool {
		if formats[i].Height != formats[j].Height {
			return formats[i].Height < formats[j].Height
		}
		return formats[i].ID < formats[j].ID
	})
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintln(tw, "ID\tEXT\tRES\tFPS\tTBR\tPROTO\tVCODEC\tACODEC\tSIZE\tNOTE"); err != nil {
		return err
	}
	for _, f := range formats {
		resolution := "-"
		if f.Width > 0 && f.Height > 0 {
			resolution = fmt.Sprintf("%dx%d", f.Width, f.Height)
		}
		size := "-"
		if bytes := f.Filesize; bytes > 0 {
			size = fmt.Sprintf("%.1fMiB", float64(bytes)/(1<<20))
		} else if bytes := f.FilesizeApprox; bytes > 0 {
			size = fmt.Sprintf("~%.1fMiB", float64(bytes)/(1<<20))
		}
		line := fmt.Sprintf("%s\t%s\t%s\t%g\t%d\t%s\t%s\t%s\t%s\t%s\n",
			f.ID, f.Ext, resolution, f.FPS, f.TBitrate, f.Protocol,
			codecOrDash(f.VCodec), codecOrDash(f.ACodec), size, f.Note)
		if _, err := fmt.Fprint(tw, line); err != nil {
			return err
		}
	}
	return tw.Flush()
}

func codecOrDash(codec string) string {
	if codec == "" || codec == "none" {
		return "-"
	}
	return codec
}
