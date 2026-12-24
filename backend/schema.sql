CREATE TABLE IF NOT EXISTS sources (
 id INT PRIMARY KEY, name VARCHAR(100), account VARCHAR(100), owner VARCHAR(100), kind VARCHAR(20), entry TEXT,
 enabled BOOLEAN DEFAULT TRUE, last_ok DATETIME, failure TEXT, failures INT DEFAULT 0, next_fetch DATETIME
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT IGNORE INTO sources(id,name,account,owner,kind,entry) VALUES(1,'最高人民法院','最高人民法院','中华人民共和国最高人民法院','官方','https://mp.weixin.qq.com/s/NRNSA48fAUXDua-I8oKHBA');
CREATE TABLE IF NOT EXISTS articles (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, source_id INT DEFAULT 1, url TEXT, url_hash CHAR(64) UNIQUE,
 title VARCHAR(512) DEFAULT '', author VARCHAR(200) DEFAULT '', published VARCHAR(40) DEFAULT '',
 original MEDIUMTEXT, cleaned MEDIUMTEXT, digest CHAR(64), images JSON, kind VARCHAR(30), fetched DATETIME,
 status VARCHAR(30) DEFAULT '待采集', reviewed BOOLEAN DEFAULT FALSE, revision INT DEFAULT 0,
 INDEX(source_id,published), INDEX(published), INDEX(digest), FULLTEXT(title,cleaned) WITH PARSER ngram
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS cleaning_versions (
 article_id BIGINT PRIMARY KEY, revision INT NOT NULL, version INT NOT NULL,
 FOREIGN KEY(article_id) REFERENCES articles(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS captures (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, article_id BIGINT REFERENCES articles(id), final_url TEXT, html MEDIUMBLOB,
 parser VARCHAR(30), fetched DATETIME DEFAULT CURRENT_TIMESTAMP, result TEXT, INDEX(article_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS cases (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, title VARCHAR(512), docket VARCHAR(160), court VARCHAR(200), cause VARCHAR(200),
 category VARCHAR(60), decided VARCHAR(40), facts MEDIUMTEXT, focus TEXT, reasoning MEDIUMTEXT, outcome TEXT, holding TEXT,
 attribute VARCHAR(30), origin TEXT, ai BOOLEAN DEFAULT FALSE, verified BOOLEAN DEFAULT FALSE, revision INT DEFAULT 1,
 INDEX(docket), INDEX(court), INDEX(cause), INDEX(decided),
 FULLTEXT(title,facts,focus,reasoning,holding) WITH PARSER ngram
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS provisions (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, law VARCHAR(200), num VARCHAR(50), body MEDIUMTEXT, issuer VARCHAR(200),
 effective VARCHAR(30) DEFAULT '', expires VARCHAR(30), validity VARCHAR(30) DEFAULT '待核实', previous_id BIGINT,
 UNIQUE(law,num,effective), INDEX(num)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS article_case (
 article_id BIGINT, case_id BIGINT, PRIMARY KEY(article_id,case_id), FOREIGN KEY(article_id) REFERENCES articles(id), FOREIGN KEY(case_id) REFERENCES cases(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS article_law (
 article_id BIGINT, law_id BIGINT, PRIMARY KEY(article_id,law_id), FOREIGN KEY(article_id) REFERENCES articles(id), FOREIGN KEY(law_id) REFERENCES provisions(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS case_law (
 case_id BIGINT, law_id BIGINT, PRIMARY KEY(case_id,law_id), FOREIGN KEY(case_id) REFERENCES cases(id), FOREIGN KEY(law_id) REFERENCES provisions(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS history (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, query TEXT, court TEXT, cause TEXT, since_date VARCHAR(20), searched DATETIME DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS batches (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, label VARCHAR(100), paused BOOLEAN DEFAULT FALSE, created DATETIME DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS dismissed_links (
 url_hash CHAR(64) PRIMARY KEY
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS jobs (
 article_id BIGINT PRIMARY KEY, batch_id BIGINT, state VARCHAR(30) DEFAULT '待采集', reason TEXT, attempts INT DEFAULT 0,
 FOREIGN KEY(batch_id) REFERENCES batches(id), FOREIGN KEY(article_id) REFERENCES articles(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT IGNORE INTO sources(id,name,account,owner,kind,entry) VALUES(2,'最高人民法院官网','典型案例发布','中华人民共和国最高人民法院','官方','https://www.court.gov.cn/zixun/gengduo/104.html');
CREATE TABLE IF NOT EXISTS discovery (
 source_id INT PRIMARY KEY, checked DATETIME, due DATETIME, message VARCHAR(255), errors INT DEFAULT 0, page_no INT DEFAULT 1
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT IGNORE INTO sources(id,name,account,owner,kind,entry) VALUES(3,'北京日报客户端','最高人民法院微信公众号','北京日报客户端','公众号转载','https://www.bjd.com.cn/common/v2/news_scroll.shtml');
INSERT IGNORE INTO discovery(source_id) VALUES (1),(2),(3);
UPDATE articles SET source_id=3 WHERE source_id=1 AND url LIKE 'https://xinwen.bjd.com.cn/content/%' AND author LIKE '%最高人民法院微信公众号%转载%';
CREATE TABLE IF NOT EXISTS statute_cache (
 cache_key CHAR(64) PRIMARY KEY, content JSON NOT NULL, checked DATETIME NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS statute_checks (
 cache_key CHAR(64) PRIMARY KEY, checked DATETIME, due DATETIME NOT NULL,
 issue VARCHAR(255) DEFAULT '', INDEX(due)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS reading_index (
 article_id BIGINT NOT NULL, case_id BIGINT NOT NULL, body MEDIUMTEXT NOT NULL,
 fingerprint CHAR(64) NOT NULL, PRIMARY KEY(article_id,case_id), INDEX(fingerprint),
 FOREIGN KEY(article_id) REFERENCES articles(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS wechat_accounts (
 name VARCHAR(100) PRIMARY KEY, position INT NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS wechat_publications (
 article_id BIGINT PRIMARY KEY, account VARCHAR(100) NOT NULL,
 FOREIGN KEY(article_id) REFERENCES articles(id) ON DELETE CASCADE,
 FOREIGN KEY(account) REFERENCES wechat_accounts(name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS article_layout (
 article_id BIGINT PRIMARY KEY, formatted MEDIUMTEXT NOT NULL,
 FOREIGN KEY(article_id) REFERENCES articles(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS library_build (
 article_id BIGINT PRIMARY KEY, edition INT NOT NULL,
 FOREIGN KEY(article_id) REFERENCES articles(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS reading_citations (
 article_id BIGINT NOT NULL, case_id BIGINT NOT NULL,
 law VARCHAR(200) NOT NULL, num VARCHAR(50) NOT NULL, label VARCHAR(120) NOT NULL,
 PRIMARY KEY(article_id,case_id,law,num,label), INDEX(law,num), INDEX(label,num),
 FOREIGN KEY(article_id,case_id) REFERENCES reading_index(article_id,case_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS reading_search (
 article_id BIGINT NOT NULL, case_id BIGINT NOT NULL, seq_no INT NOT NULL, content MEDIUMTEXT NOT NULL, FULLTEXT(content) WITH PARSER ngram,
 PRIMARY KEY(article_id,case_id), FOREIGN KEY(article_id,case_id) REFERENCES reading_index(article_id,case_id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS personal_vaults (
 public_id BINARY(32) PRIMARY KEY, version INT UNSIGNED NOT NULL,
 envelope MEDIUMBLOB NOT NULL, signature BINARY(64) NOT NULL,
 updated DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS legacy_case_links (
 article_id BIGINT NOT NULL, old_case_id BIGINT NOT NULL, case_id BIGINT NOT NULL, prior_record JSON NOT NULL,
 PRIMARY KEY(article_id,old_case_id), FOREIGN KEY(article_id) REFERENCES articles(id) ON DELETE CASCADE,
 FOREIGN KEY(case_id) REFERENCES cases(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
