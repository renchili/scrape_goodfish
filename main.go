package main

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	// 请先在终端运行：go get -u github.com/chromedp/chromedp
	// 如果仍报错，请检查 GOPATH 和 Go Module 配置
	"github.com/chromedp/chromedp"
)

type Item struct {
	Text string `json:"text"`
	URL  string `json:"url"`
}

type Config struct {
	Query           string
	RefreshInterval time.Duration
	Limit           int
	ExcludeKeywords []string
}

func defaultConfig() Config {
	return Config{
		Query:           "iphone",
		RefreshInterval: 60 * time.Second,
		Limit:           30,
		ExcludeKeywords: []string{"登录", "搜索", "消息"},
	}
}


func newDebugLogger(enabled bool) (*log.Logger, func(), error) {
	if !enabled {
		return nil, func() {}, nil
	}

	baseDir := "."
	if d, err := os.UserCacheDir(); err == nil {
		baseDir = filepath.Join(d, "scrape", "logs")
	}
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return nil, func() {}, err
	}

	name := "debug-" + time.Now().Format("20060102-150405") + ".log"
	path := filepath.Join(baseDir, name)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, func() {}, err
	}
	l := log.New(f, "", log.LstdFlags|log.Lmicroseconds)
	l.Printf("debug log enabled")
	fmt.Println("debug 日志：", path)
	return l, func() { _ = f.Close() }, nil
}

func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		if i := strings.IndexByte(raw, '?'); i >= 0 {
			raw = raw[:i]
		}
		if i := strings.IndexByte(raw, '#'); i >= 0 {
			raw = raw[:i]
		}
		return raw
	}
	u.RawQuery = ""
	u.Fragment = ""
	if u.Scheme == "" && u.Host == "" {
		return u.Path
	}
	return u.Scheme + "://" + u.Host + u.Path
}

func hashString(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func findChromeExec() (string, error) {
	if p := os.Getenv("CHROME_PATH"); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
		return "", fmt.Errorf("CHROME_PATH 指向的路径不存在：%s", p)
	}

	var baseDirs []string
	if exePath, err := os.Executable(); err == nil {
		baseDirs = append(baseDirs, filepath.Dir(exePath))
	}
	if wd, err := os.Getwd(); err == nil {
		baseDirs = append(baseDirs, wd)
	}

	if runtime.GOOS == "windows" {
		for _, base := range baseDirs {
			local := []string{
				filepath.Join(base, "chromium", "chrome.exe"),
				filepath.Join(base, "chrome-win64", "chrome.exe"),
				filepath.Join(base, "chrome", "chrome.exe"),
				filepath.Join(base, "Chromium", "chrome.exe"),
				filepath.Join(base, "Chrome", "chrome.exe"),
			}
			for _, p := range local {
				if _, err := os.Stat(p); err == nil {
					return p, nil
				}
			}
		}

		for _, name := range []string{"chrome.exe", "msedge.exe"} {
			if p, err := exec.LookPath(name); err == nil {
				return p, nil
			}
		}

		pf := os.Getenv("ProgramFiles")
		pf86 := os.Getenv("ProgramFiles(x86)")
		la := os.Getenv("LocalAppData")

		absCandidates := []string{
			filepath.Join(pf, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf86, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(la, "Google", "Chrome", "Application", "chrome.exe"),
			filepath.Join(pf, "Microsoft", "Edge", "Application", "msedge.exe"),
			filepath.Join(pf86, "Microsoft", "Edge", "Application", "msedge.exe"),
		}
		for _, p := range absCandidates {
			if p == "" {
				continue
			}
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}

		if p, err := extractEmbeddedChromiumWin64(); err == nil {
			return p, nil
		}

		return "", fmt.Errorf("未找到可用浏览器。可安装 Chrome/Edge，或把便携浏览器放到程序目录下的 chromium/ 或 chrome-win64/，或设置 CHROME_PATH 指向 chrome.exe，或在 Windows 构建时使用 -tags embed_chromium 并内置 chromium/chrome-win64.zip")
	}

	for _, base := range baseDirs {
		local := []string{
			filepath.Join(base, "chromium", "chrome"),
			filepath.Join(base, "chromium", "chromium"),
			filepath.Join(base, "chrome"),
		}
		for _, p := range local {
			if _, err := os.Stat(p); err == nil {
				return p, nil
			}
		}
	}

	candidates := []string{
		"google-chrome",
		"google-chrome-stable",
		"chromium",
		"chromium-browser",
	}

	for _, name := range candidates {
		if p, err := exec.LookPath(name); err == nil {
			return p, nil
		}
	}

	absCandidates := []string{
		"/usr/bin/google-chrome",
		"/usr/bin/google-chrome-stable",
		"/usr/bin/chromium",
		"/usr/bin/chromium-browser",
		"/snap/bin/chromium",
	}
	for _, p := range absCandidates {
		if _, err := os.Stat(p); err == nil {
			return p, nil
		}
	}

	return "", fmt.Errorf("未找到 Chrome/Chromium，可安装 google-chrome 或 chromium，或设置环境变量 CHROME_PATH 指向浏览器可执行文件")
}

func run(cfg Config, dbg *log.Logger) error {
	execPath, err := findChromeExec()
	if err != nil {
		return err
	}

	if dbg != nil {
		dbg.Printf("browser=%s", filepath.Base(execPath))
		if out, err := exec.Command(execPath, "--version").CombinedOutput(); err == nil {
			dbg.Printf("browser_version=%s", strings.TrimSpace(string(out)))
		}
	}

	if runtime.GOOS == "windows" {
		if exeFile, err := os.Executable(); err == nil {
			_ = os.Chdir(filepath.Dir(exeFile))
		}
	}

	profileOverride := ""
	userDataDir := "./goofish_profile"
	if runtime.GOOS == "windows" {
		// Windows 下优先使用 LocalAppData（UserCacheDir）而不是 Roaming（UserConfigDir）
		if dir, err := os.UserCacheDir(); err == nil {
			userDataDir = filepath.Join(dir, "scrape", "goofish_profile")
		} else if dir, err := os.UserConfigDir(); err == nil {
			userDataDir = filepath.Join(dir, "scrape", "goofish_profile")
		}
	} else {
		if dir, err := os.UserCacheDir(); err == nil {
			userDataDir = filepath.Join(dir, "scrape", "goofish_profile")
		}
	}

	if profileOverride == "" {
		profileOverride = os.Getenv("GOOFISH_PROFILE_DIR")
	}
	if profileOverride != "" {
		userDataDir = profileOverride
	}

	_ = os.MkdirAll(userDataDir, 0o755)
	fmt.Println("Profile 目录：", userDataDir)
	if dbg != nil {
		dbg.Printf("profile_dir_hash=%s", hashString(userDataDir))
	}

	opts := append(chromedp.DefaultExecAllocatorOptions[:],
		chromedp.ExecPath(execPath),
		chromedp.UserDataDir(userDataDir),
		chromedp.NoFirstRun,
		chromedp.NoDefaultBrowserCheck,
		chromedp.Flag("headless", false),
		chromedp.Flag("disable-blink-features", "AutomationControlled"),
		chromedp.Flag("start-maximized", true),
		chromedp.UserAgent("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"),
	)
	allocCtx, cancelAlloc := chromedp.NewExecAllocator(context.Background(), opts...)
	defer cancelAlloc()

	ctx, cancelCtx := chromedp.NewContext(allocCtx)
	defer cancelCtx()

	fmt.Println("打开浏览器中，首次运行请手动登录。")
	if err := ensureLoggedIn(ctx, "https://www.goofish.com"); err != nil {
		return err
	}
	if err := chromedp.Run(ctx,
		chromedp.Navigate("https://www.goofish.com"),
		chromedp.Sleep(3*time.Second),
	); err != nil {
		return err
	}

	fmt.Println("请在闲鱼页面内输入搜索内容并设置筛选条件，然后点击搜索。")
	fmt.Println("程序检测到进入搜索结果页后会自动开始监控。")

	searchURL, err := waitUserSearchURL(ctx)
	if err != nil {
		return err
	}
	if dbg != nil {
		dbg.Printf("search_url=%s", redactURL(searchURL))
	}

	if err := ensureLoggedIn(ctx, searchURL); err != nil {
		return err
	}

	filterState, _ := captureFilterState(ctx)
	if dbg != nil && filterState.Found {
		dbg.Printf("filter_price=%s-%s", filterState.MinPrice, filterState.MaxPrice)
	}

	if err := forceClickLatest(ctx); err == nil {
		var u string
		if err := chromedp.Run(ctx, chromedp.Location(&u)); err == nil && u != "" {
			searchURL = u
			if dbg != nil {
				dbg.Printf("search_url_locked=%s", redactURL(searchURL))
			}
		}
	}

	seen := map[string]bool{}
	items, err := fetchItems(ctx, cfg.ExcludeKeywords, cfg.Limit)
	if err == nil {
		for _, it := range items {
			if it.URL != "" {
				seen[it.URL] = true
			}
		}
		fmt.Printf("初始化完成，当前记录 %d 条商品。\n", len(seen))
	} else {
		fmt.Println("初始化抓取失败:", err)
	}

	ticker := time.NewTicker(cfg.RefreshInterval)
	defer ticker.Stop()

	fmt.Printf("开始监控，每 %d 秒刷新一次。按 Ctrl+C 退出。\n", int(cfg.RefreshInterval.Seconds()))

	for {
		<-ticker.C

		if st, err := captureFilterState(ctx); err == nil {
			if st.Found {
				filterState = st
				if dbg != nil {
					dbg.Printf("filter_price=%s-%s", filterState.MinPrice, filterState.MaxPrice)
				}
			}
		}

		err := chromedp.Run(ctx,
			chromedp.Navigate(searchURL),
			chromedp.Sleep(6*time.Second),
		)
		if err != nil {
			fmt.Println("刷新失败:", err)
			continue
		}

		if err := ensureLoggedIn(ctx, searchURL); err != nil {
			fmt.Println("需要登录:", err)
			continue
		}

		if err := applyFilterState(ctx, filterState); err != nil {
			fmt.Println("重放筛选失败:", err)
		}

		if err := forceClickLatest(ctx); err != nil {
			fmt.Println("点击最新失败:", err)
			continue
		}
		{
			var u string
			if err := chromedp.Run(ctx, chromedp.Location(&u)); err == nil && u != "" {
				searchURL = u
			}
		}

		items, err := fetchItems(ctx, cfg.ExcludeKeywords, cfg.Limit)
		if err != nil {
			fmt.Println("抓取失败:", err)
			continue
		}

		var newItems []Item
		for _, it := range items {
			if it.URL == "" {
				continue
			}
			if !seen[it.URL] {
				seen[it.URL] = true
				newItems = append(newItems, it)
			}
		}

		if len(newItems) == 0 {
			fmt.Println(time.Now().Format("15:04:05"), "暂无新结果")
			continue
		}

		fmt.Println("发现新商品：")
		b, _ := json.MarshalIndent(newItems, "", "  ")
		fmt.Println(string(b))
	}
}

func main() {
	debug := flag.Bool("debug", false, "收集 debug 日志（不记录敏感信息）")
	flag.Parse()

	dbg, closeDbg, err := newDebugLogger(*debug)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		if runtime.GOOS == "windows" {
			_, _ = fmt.Fprint(os.Stderr, "\nPress Enter to exit...")
			_, _ = bufio.NewReader(os.Stdin).ReadBytes('\n')
		}
		os.Exit(1)
	}
	defer closeDbg()

	cfg := defaultConfig()

	err = run(cfg, dbg)
	if err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
	}
	if runtime.GOOS == "windows" {
		_, _ = fmt.Fprint(os.Stderr, "\nPress Enter to exit...")
		_, _ = bufio.NewReader(os.Stdin).ReadBytes('\n')
	}
	if err != nil {
		os.Exit(1)
	}
}

func forceClickLatest(ctx context.Context) error {
	var clicked bool

	err := chromedp.Run(ctx,
		chromedp.Evaluate(`
			(() => {
				const nodes = Array.from(document.querySelectorAll('span, div, button'));

				const latest = nodes.find(n => {
					const text = (n.innerText || '').trim();
					return text === '最新' || text === '最新排序';
				});

				if (!latest) {
					return false;
				}

				latest.scrollIntoView({block: 'center', inline: 'center'});

				latest.dispatchEvent(new MouseEvent('mousedown', {
					bubbles: true,
					cancelable: true,
					view: window
				}));

				latest.dispatchEvent(new MouseEvent('mouseup', {
					bubbles: true,
					cancelable: true,
					view: window
				}));

				latest.dispatchEvent(new MouseEvent('click', {
					bubbles: true,
					cancelable: true,
					view: window
				}));

				return true;
			})()
		`, &clicked),
		chromedp.Sleep(3*time.Second),
	)

	if err != nil {
		return err
	}

	if !clicked {
		return fmt.Errorf("未找到“最新”排序按钮")
	}

	return nil
}

func fetchItems(ctx context.Context, exclude []string, limit int) ([]Item, error) {
	var items []Item
	if limit <= 0 {
		limit = 30
	}

	excludeJSON, err := json.Marshal(exclude)
	if err != nil {
		return nil, err
	}

	script := fmt.Sprintf(`
		(() => {
			const excludes = %s;
			const anchors = Array.from(document.querySelectorAll('a[href*="item"]'));

			return anchors
				.map(a => {
					const text = (a.innerText || '').trim();
					const url = a.href || '';

					return {
						text,
						url
					};
				})
				.filter(x => {
					if (!x.text || !x.url || !x.url.includes('item')) {
						return false;
					}
					for (const k of excludes) {
						if (k && x.text.includes(k)) {
							return false;
						}
					}
					return true;
				})
				.slice(0, %d);
		})()
	`, string(excludeJSON), limit)

	err = chromedp.Run(ctx,
		chromedp.Evaluate(script, &items),
	)

	return items, err
}

func waitUserSearchURL(ctx context.Context) (string, error) {
	var last string
	var lastChanged time.Time
	announced := false
	deadline := time.Now().Add(10 * time.Minute)

	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		default:
		}

		var current string
		if err := chromedp.Run(ctx, chromedp.Location(&current)); err != nil {
			return "", err
		}

		if isLoginURL(current) {
			last = ""
			lastChanged = time.Time{}
			announced = false
			time.Sleep(2 * time.Second)
			continue
		}

		low := strings.ToLower(current)
		isSearch := strings.Contains(low, "/search") || strings.Contains(low, "search?")
		if !isSearch {
			last = ""
			lastChanged = time.Time{}
			announced = false
			time.Sleep(2 * time.Second)
			continue
		}

		if !announced {
			fmt.Println("已进入搜索结果页，请继续调整筛选条件；URL 30 秒内不再变化后自动开始监控。")
			announced = true
		}

		now := time.Now()
		if current != last {
			last = current
			lastChanged = now
		}
		if !lastChanged.IsZero() && now.Sub(lastChanged) >= 30*time.Second {
			return last, nil
		}

		time.Sleep(2 * time.Second)
	}

	if last != "" {
		return "", fmt.Errorf("等待锁定筛选条件超时，当前：%s", redactURL(last))
	}
	return "", fmt.Errorf("等待进入搜索页超时")
}

type FilterState struct {
	Found    bool   `json:"found"`
	MinPrice string `json:"min"`
	MaxPrice string `json:"max"`
}

func captureFilterState(ctx context.Context) (FilterState, error) {
	var st FilterState
	_ = chromedp.Run(ctx, chromedp.Evaluate(`
		(() => {
			const isVisible = el => !!(el && (el.offsetParent || (el.getClientRects && el.getClientRects().length)));
			const inputs = Array.from(document.querySelectorAll('input')).filter(isVisible);
			const priceInputs = inputs.filter(i => {
				const ph = (i.placeholder || '');
				const type = (i.getAttribute('type') || '');
				const im = (i.getAttribute('inputmode') || '');
				const aria = (i.getAttribute('aria-label') || '');
				const name = (i.name || '');
				const hint = (ph + ' ' + aria + ' ' + name);
				return ph.includes('￥') || ph.includes('¥') || hint.includes('价格') || hint.includes('最低') || hint.includes('最高') || im === 'numeric' || type === 'number';
			});
			if (priceInputs.length < 2) {
				return {found:false, min:'', max:''};
			}

			const rect = el => {
				try { return el.getBoundingClientRect(); } catch (_) { return {x:0,y:0,width:0,height:0}; }
			};
			const dist = (a, b) => {
				const ra = rect(a);
				const rb = rect(b);
				const dy = Math.abs(ra.y - rb.y);
				const dx = Math.abs(ra.x - rb.x);
				return dy * 1000 + dx;
			};

			let bestA = null;
			let bestB = null;
			let best = null;
			for (let i = 0; i < Math.min(priceInputs.length, 12); i++) {
				for (let j = i + 1; j < Math.min(priceInputs.length, 12); j++) {
					const a = priceInputs[i];
					const b = priceInputs[j];
					const d = dist(a, b);
					if (best === null || d < best) {
						best = d;
						bestA = a;
						bestB = b;
					}
				}
			}
			if (!bestA || !bestB) {
				bestA = priceInputs[0];
				bestB = priceInputs[1];
			}

			return {found:true, min:(bestA.value || '').trim(), max:(bestB.value || '').trim()};
		})()
	`, &st))
	return st, nil
}

func applyFilterState(ctx context.Context, st FilterState) error {
	if !st.Found {
		return nil
	}

	payload, err := json.Marshal(map[string]string{"min": st.MinPrice, "max": st.MaxPrice})
	if err != nil {
		return err
	}

	for i := 0; i < 10; i++ {
		var status string
		err := chromedp.Run(ctx, chromedp.Evaluate(fmt.Sprintf(`
			(() => {
				const st = %s;
				const isVisible = el => !!(el && (el.offsetParent || (el.getClientRects && el.getClientRects().length)));
				const inputs = Array.from(document.querySelectorAll('input')).filter(isVisible);
				const priceInputs = inputs.filter(i => {
					const ph = (i.placeholder || '');
					const type = (i.getAttribute('type') || '');
					const im = (i.getAttribute('inputmode') || '');
					const aria = (i.getAttribute('aria-label') || '');
					const name = (i.name || '');
					const hint = (ph + ' ' + aria + ' ' + name);
					return ph.includes('￥') || ph.includes('¥') || hint.includes('价格') || hint.includes('最低') || hint.includes('最高') || im === 'numeric' || type === 'number';
				});
				if (priceInputs.length < 2) return 'no_inputs';

				const rect = el => {
					try { return el.getBoundingClientRect(); } catch (_) { return {x:0,y:0,width:0,height:0}; }
				};
				const dist = (a, b) => {
					const ra = rect(a);
					const rb = rect(b);
					const dy = Math.abs(ra.y - rb.y);
					const dx = Math.abs(ra.x - rb.x);
					return dy * 1000 + dx;
				};

				let bestA = null;
				let bestB = null;
				let best = null;
				for (let i = 0; i < Math.min(priceInputs.length, 12); i++) {
					for (let j = i + 1; j < Math.min(priceInputs.length, 12); j++) {
						const a = priceInputs[i];
						const b = priceInputs[j];
						const d = dist(a, b);
						if (best === null || d < best) {
							best = d;
							bestA = a;
							bestB = b;
						}
					}
				}
				if (!bestA || !bestB) {
					bestA = priceInputs[0];
					bestB = priceInputs[1];
				}

				const setValue = (input, v) => {
					try { input.focus(); } catch (_) {}
					try {
						const desc = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value');
						if (desc && desc.set) {
							desc.set.call(input, v);
						} else {
							input.value = v;
						}
					} catch (_) {
						input.value = v;
					}
					input.dispatchEvent(new Event('input', {bubbles:true}));
					input.dispatchEvent(new Event('change', {bubbles:true}));
					try {
						input.dispatchEvent(new KeyboardEvent('keydown', {bubbles:true, key:'Enter', code:'Enter'}));
						input.dispatchEvent(new KeyboardEvent('keyup', {bubbles:true, key:'Enter', code:'Enter'}));
					} catch (_) {}
					try { input.blur(); } catch (_) {}
				};

				setValue(bestA, st.min);
				setValue(bestB, st.max);
				return 'ok';
			})()
		`, string(payload)), &status))
		if err != nil {
			return err
		}
		if status == "ok" {
			_ = chromedp.Run(ctx, chromedp.Sleep(800*time.Millisecond))
			return nil
		}
		_ = chromedp.Run(ctx, chromedp.Sleep(1*time.Second))
	}

	return fmt.Errorf("重放价格筛选失败")
}

func ensureLoggedIn(ctx context.Context, url string) error {
	var current string
	if err := chromedp.Run(ctx,
		chromedp.Navigate(url),
		chromedp.Sleep(2*time.Second),
		chromedp.Location(&current),
	); err != nil {
		return err
	}

	if !isLoginURL(current) {
		return nil
	}

	fmt.Println("检测到登录页，请在弹出的浏览器中完成登录（程序会自动继续）。")

	deadline := time.Now().Add(5 * time.Minute)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		if err := chromedp.Run(ctx, chromedp.Location(&current)); err != nil {
			return err
		}
		if !isLoginURL(current) {
			return nil
		}
		time.Sleep(2 * time.Second)
	}

	return fmt.Errorf("登录等待超时，仍在登录页：%s", redactURL(current))
}

func isLoginURL(u string) bool {
	u = strings.ToLower(u)
	return strings.Contains(u, "login") || strings.Contains(u, "passport") || strings.Contains(u, "signin") || strings.Contains(u, "oauth")
}
