package main

import (
	"database/sql"
	"strconv"
)

const jobTables = ` FROM jobs j JOIN articles a ON a.id=j.article_id
 JOIN sources s ON s.id=a.source_id JOIN batches b ON b.id=j.batch_id
 WHERE (?=0 OR a.source_id=?)`

// 暂停只影响尚未开始的任务。它们仍在待采集队列中。
const waitingPaused = "(j.state='待采集' AND (b.paused OR NOT s.enabled))"

func deleteJob(tx *sql.Tx, id int) {
	// 加锁后再次判断，避免从过期的列表中删掉刚开始下载或已补录的文章。
	found := rows(tx, `SELECT j.batch_id,a.url_hash FROM jobs j JOIN articles a ON a.id=j.article_id
	 WHERE j.article_id=? AND j.state IN ('待采集','待处理') AND a.status IN ('待采集','待处理')
	 AND a.revision=0 AND a.url_hash IS NOT NULL FOR UPDATE`, id)
	require(len(found) == 1, "任务已变化，只有未入库的待采集或待处理任务可以删除，请刷新")
	exec(tx, "INSERT IGNORE INTO dismissed_links(url_hash) VALUES(?)", found[0]["url_hash"])
	exec(tx, "DELETE FROM captures WHERE article_id=?", id)
	exec(tx, "DELETE FROM jobs WHERE article_id=?", id)
	exec(tx, "DELETE FROM articles WHERE id=?", id)
	exec(tx, "DELETE FROM batches WHERE id=? AND NOT EXISTS (SELECT 1 FROM jobs WHERE batch_id=?)", found[0]["batch_id"], found[0]["batch_id"])
}

func jobList(r Request) any {
	require(r.SourceID >= 0 && r.SourceID <= 3, "采集来源无效")
	base := jobTables + " AND (?='' OR a.title LIKE ? ESCAPE '!')"
	where := base
	filters := []any{r.SourceID, r.SourceID, r.Label, like(r.Label)}
	args := filters
	switch r.State {
	case "":
	case "已暂停":
		where += " AND " + waitingPaused
	case "待采集", "采集中", "已完成", "待处理", "人工完成":
		where += " AND j.state=?"
		args = append(args, r.State)
	default:
		panic(problem("任务状态无效"))
	}
	const selectJobs = `SELECT j.*,a.source_id,b.label,b.paused,s.enabled,a.url,a.title,a.fetched,a.published,
 (SELECT final_url FROM captures WHERE article_id=a.id ORDER BY id DESC LIMIT 1) final_url`
	const orderJobs = ` ORDER BY a.published DESC,j.article_id DESC`
	page := max(0, r.Page)
	if !r.WithCounts {
		return rows(db, selectJobs+where+orderJobs+" LIMIT 21 OFFSET ?", append(args, page*20)...)
	}
	// 同一快照下计算筛选数量和结果，重试或自动完成后收回已空的末页。
	counts := map[string]int{}
	var items []map[string]string
	transaction(func(tx *sql.Tx) {
		for _, row := range rows(tx, "SELECT j.state,COUNT(*) n,SUM("+waitingPaused+") paused"+base+" GROUP BY j.state", filters...) {
			n, e := strconv.Atoi(row["n"])
			check(e)
			paused, e := strconv.Atoi(row["paused"])
			check(e)
			counts[""] += n
			counts[row["state"]] = n
			counts["已暂停"] += paused
		}
		page = min(page, max(0, counts[r.State]-1)/20)
		items = rows(tx, selectJobs+where+orderJobs+" LIMIT 20 OFFSET ?", append(args, page*20)...)
	})
	return map[string]any{"Items": items, "Counts": counts, "Page": page}
}
