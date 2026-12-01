// SPDX-License-Identifier: GPL-3.0-only
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"

	"fanqie-dl/internal/fanqie"
)

func runRank(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	f := flag.NewFlagSet("rank", flag.ContinueOnError)
	f.SetOutput(stderr)
	category := f.String("category", "", "分类名称或 ID（必填，使用 --list 查看）")
	gender := f.String("gender", "male", "male 男频 / female 女频")
	kind := f.String("type", "read", "read 阅读榜 / new 新书榜")
	limit := f.Int("limit", 100, "榜单数量，1–100")
	list := f.Bool("list", false, "列出所选男频／女频的榜单分类")
	asJSON := f.Bool("json", false, "输出 JSON")
	timeout := f.Duration("timeout", 20*time.Second, "每个 HTTP 请求的超时时间")
	f.Usage = func() {
		fmt.Fprintln(stderr, "用法：fanqie-dl rank --category 分类 [选项]\n      fanqie-dl rank --list [--gender male|female] [--json]\n官网按分类提供榜单，没有全站总榜。")
		f.PrintDefaults()
	}
	if err := f.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if f.NArg() != 0 || *timeout <= 0 || *limit < 1 || *limit > 100 || (*gender != "male" && *gender != "female") || (*kind != "read" && *kind != "new") {
		return errors.New("rank requires gender male/female, type read/new, limit 1–100, timeout > 0 and no positional arguments")
	}
	if (*list && *category != "") || (!*list && strings.TrimSpace(*category) == "") {
		return errors.New("use rank --category 分类 to fetch a ranking, or rank --list to list categories")
	}
	client := fanqie.NewClient(*timeout)
	w := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	if *list {
		categories, err := client.RankCategories(ctx, *gender)
		if err != nil {
			return err
		}
		if *asJSON {
			return json.NewEncoder(stdout).Encode(categories)
		}
		fmt.Fprintf(w, "分类 ID (%s)\t分类\n", *gender)
		for _, entry := range categories {
			fmt.Fprintf(w, "%s\t%s\n", entry.ID, oneLine(entry.Name))
		}
		return w.Flush()
	}
	result, err := client.Rank(ctx, *gender, *kind, *category, *limit)
	if err != nil {
		return err
	}
	if *asJSON {
		return json.NewEncoder(stdout).Encode(result)
	}
	genderName, kindName := "男频", "阅读榜"
	if *gender == "female" {
		genderName = "女频"
	}
	if *kind == "new" {
		kindName = "新书榜"
	}
	fmt.Fprintf(w, "%s · %s · %s：前 %d 本（榜单共 %d 本）\n", genderName, oneLine(result.Category.Name), kindName, len(result.Books), result.Total)
	fmt.Fprintln(w, "排名\t书籍 ID\t书名\t作者\t阅读人数")
	for _, book := range result.Books {
		fmt.Fprintf(w, "%d\t%s\t%s\t%s\t%s\n", book.Position, book.ID, oneLine(book.Title), oneLine(book.Author), oneLine(book.ReadCount))
	}
	return w.Flush()
}
