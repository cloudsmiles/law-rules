import argparse
import json
import sys
import urllib.error
import urllib.request

from parser import parse_article


def fetch(url: str) -> tuple[int, str, str]:
    request = urllib.request.Request(
        url,
        headers={
            "User-Agent": (
                "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) "
                "AppleWebKit/537.36 Chrome/131 Safari/537.36"
            )
        },
    )
    try:
        with urllib.request.urlopen(request, timeout=20) as response:
            return response.status, response.geturl(), response.read().decode(
                "utf-8", errors="replace"
            )
    except urllib.error.HTTPError as error:
        body = error.read().decode("utf-8", errors="replace")
        return error.code, error.geturl(), body


def main() -> int:
    argument_parser = argparse.ArgumentParser(description="微信公众号文章采集可行性 spike")
    argument_parser.add_argument("url", help="微信公众号文章 URL")
    arguments = argument_parser.parse_args()

    status, final_url, body = fetch(arguments.url)
    article = parse_article(body)
    result = {
        "http_status": status,
        "final_url": final_url,
        "captcha_required": article.captcha_required,
        "title": article.title,
        "author": article.author,
        "publish_timestamp": article.publish_timestamp,
        "content_characters": len(article.content),
        "content_preview": article.content[:200],
    }
    print(json.dumps(result, ensure_ascii=False, indent=2))
    return 0 if not article.captcha_required and article.title else 2


if __name__ == "__main__":
    sys.exit(main())
