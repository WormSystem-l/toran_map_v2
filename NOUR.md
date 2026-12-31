# NOUR.md — خطة تطوير Toran_MAP v2

> ملف مهام حي بيني وبين Nour.
> القاعدة: **مفيش مرحلة تتحسب خلصت غير لما تتجرب فعلياً على سيرفر الاختبار، ولو نجحت نعمل commit + push على GitHub.**

---

## 0. الحالة الحالية (Baseline — قبل أي تطوير)

| بند | القيمة |
|---|---|
| الريبو | `WormSystem-l/toran_map_v2` (public) |
| المسار المحلي | `/workspace/toran_map_v2` |
| آخر كوميت | `282d67d` (P0 مرفوع — انظر سجل التنفيذ) |
| Go | `go1.22.2 linux/arm64` (GOROOT=/usr/local/gotmp/usr/lib/go-1.22) |
| `go build ./...` | ✅ ناجح |
| `go vet` | ✅ نظيف بعد P0 |
| بيئة الاختبار | `/workspace/testsrv` — سيرفر Go محلي مصاب بـ SQLi على `127.0.0.1:8080` |

### نتيجة الفحص المرجعية (قبل التطوير)
```
الهدف: http://127.0.0.1:8080/item.php?id=1
النتيجة: 15 finding (Critical 2 / High 13) في 2.0 ثانية
الصحيح: 2  (Error-Based + Boolean-Based)
الغلط:  ~8 False Positive + 4 مكررين على نفس السبب الجذري
الدقة: ~53%
```
> **معيار النجاح النهائي لمرحلة P0: نفس الفحص يطلّع 2 finding صحيحين بدل 15.**

---

## 1. قواعد الشغل (Protocol)

1. **برانش لكل مرحلة**: `fix/p0-precision`, `feat/p1-request-control`, `feat/p2-diff-engine`, `feat/p3-fingerprint-tamper`, `feat/p4-differentiators`.
2. **دورة كل مهمة**: `كود` → `go build ./...` → `go vet ./...` → **تشغيل على testsrv** → مقارنة النتيجة بمعيار القبول → لو نجح: `git commit` → `git push` → تحديث الـ ✅ في الملف ده.
3. **مفيش "خلصت" من غير دليل**: كل بند جنبه ناتج التشغيل الفعلي (عدد findings / زمن / exit code).
4. **الرجوع للخلف مسموح**: لو التعديل خرّب نتيجة صح، نعمل revert ونعيد التفكير.
5. **الأمان**: ممنوع أي testing على هدف مش بتاعنا أو بدون تصريح. كل الاختبارات محلياً أو على labs (DVWA / Juice Shop / WebGoat).

---

## 2. المرجعية الاحترافية (Methodology)

الخطة مبنية على المعايير دي، مش على الاجتهاد:

- **OWASP WSTG — WSTG-INPV-05 (Testing for SQL Injection)**: تقسيم الاختبار لـ Error-Based / Boolean / Time / UNION / Stacked / Out-of-Band، وشرط التأكيد (Confirmation) قبل التبليغ.
- **OWASP ASVS 5.x — V1/V5 (Input Validation & Injection)**: التحقق قبل التبليغ، وتقليل الـ False Positives.
- **PTES Technical Guidelines — Intelligence Gathering + Vulnerability Analysis**: مرحلة fingerprint قبل الهجوم، وترتيب الاختبارات من الأرخص للأغلى.
- **NIST SP 800-115**: فصل Discovery عن Verification عن Reporting.
- **sqlmap — ترتيب تقنيات الكشف**: heuristic → error-based → boolean-blind → time-blind → UNION → stacked → inline → OOB. (الترتيب ده مقصود: أقل ضجيج وأسرع نتيجة أولاً، والأغلى آخراً.)
- **CWE-89**: تصنيف النتائج والـ root cause grouping.

---

## 3. المراحل (Roadmap)

### P0 — الدقة والتصليح (Precision & Correctness) 🔴 أولوية قصوى
**البرانش:** `fix/p0-precision`
**معيار القبول:** نفس فحص الـ baseline → **2 findings** (Error-Based + Boolean) بدل 15 + `go vet` نظيف.

- [x] **P0.1 — Confirmation Gate**
  - ممنوع أي finding من الـ signature matching لوحده.
  - الشرط: دليل ديفرينشل (status/body similarity/timing) أو خطأ DB صريح في الـ body مربوط بالبايلود.
  - الـ signature يبقى `corroboration` بس (corroborate مش proof).
- [x] **P0.2 — Location Binding**
  - البايلود يتبعت في نفس مكان الباراميتر، والتغيير لازم يظهر في نفس الاستجابة.
  - لو اتبعت في Header/POST والـ target مش بيقراهم → ارفض الـ finding.
- [x] **P0.3 — Dedup + Root-Cause Grouping**
  - grouping بالـ (parameter + sink + vector family) عشان 10 vectors لنفس السبب = finding واحد بـ evidence متعدد.
- [x] **P0.4 — Severity داينميك**
  - الخطورة تتحدد بنوع الدليل مش بنوع الفيكتور. ممنوع Critical من غير دليل Critical (extraction/OOB مؤكد).
- [x] **P0.5 — Fix `pct()`** (`1000%%` → `100%`)
- [x] **P0.6 — Fix `go vet`** (`main.go:109` — `fmt.Fprintln` redundant newline)
- [x] **P0.7 — إخفاء أسرار الـ proxy**
  - `-proxy` من الـ CLI ينحفظ/يُقرأ من env أو ملف بصلاحيات مقفولة، وممنوع يظهر في `ps`/history.
- [x] **P0.8 — Regression test**
  - `scanner/*_test.go` بيتأكد إن الـ 15 finding بقوا 2، والـ FP cases بترجع 0.

**ناتج التشغيل المطلوب توثيقه:** `go test ./...` + عدد findings قبل/بعد.

---

### P1 — التحكم الكامل في الريكوست (Request Control)
**البرانش:** `feat/p1-request-control`
**معيار القبول:** فحص هدف محتاج لوجين/CSRF/JSON يشتغل ويعطي نتيجة صحيحة.

- [ ] `-H` متعدد (header injection من المستخدم)
- [ ] `--cookie` + cookie jar + refresh تلقائي لـ CSRF token
- [ ] `--data` / `--json` / `--multipart` / `--method`
- [ ] `--ua` + بروفايلات UA واقعية
- [ ] `--proxy http://` و `socks5://` + `--insecure` (TLS)
- [ ] `--rate-limit` (req/s) + backoff تلقائي على 429/503 (`Retry-After`)
- [ ] `--redirect-policy` (follow / no-follow / same-host)
- [ ] `--timeout` + `--retries` منفصلين للاتصال والقراءة
- [ ] **اختبار**: سيرفر يتطلب توكن CSRF + كوكي + POST JSON، والأداة تلاقي الحقن فيه.

---

### P2 — محرك كشف إحصائي (Statistical Differential Engine)
**البرانش:** `feat/p2-diff-engine`
**معيار القبول:** صفر False Positive على صفحة فيها timestamps/إعلانات/UUID/CSRF، ونفس الحساسية على الثغرة الحقيقية.

- [ ] **P2.1** 5 عينات baseline (مش عينة واحدة) → median + MAD
- [ ] **P2.2** threshold متكيّف لكل هدف (مبني على توزيع عينات الـ baseline نفسه)
- [ ] **P2.3** مقارنة على مستويات: status + content-type + body similarity + header diff + طول الرد
- [ ] **P2.4** shingles/n-grams أو SimHash بدل مقارنة توكنز كاملة
- [ ] **P2.5** Time-based: 3–5 قياسات + median + فلتر jitter + تحقق علاقة خطية `SLEEP(2)`/`SLEEP(4)`
- [ ] **P2.6** Confidence score (0.0–1.0) لكل finding + عتبة إبلاغ قابلة للتعديل
- [ ] **P2.7** Verification phase: تأكيد بمجموعة بايلودات مستقلة (مش نفس البايلود)
- [ ] **P2.8** اختبار: صفحة Noise-heavy (تواريخ + UUID + عشوائي) → 0 FP، والصفحة المصابة → TP.

---

### P3 — التنافسية مع أدوات السوق (Fingerprint / Tamper / Crawl)
**البرانش:** `feat/p3-fingerprint-tamper`
**معيار القبول:** تقليل عدد الريکوستات ≥ 50% على هدف معروف DBMS، وتغطية نقاط حقن أكتر من الـ baseline.

- [ ] **P3.1** DBMS Fingerprinting (MySQL/MSSQL/Postgres/Oracle/SQLite) + gating للبايلودات
- [ ] **P3.2** ترتيب الفيكتورز زي sqlmap: heuristic → error → boolean → time → union → stacked → inline → OOB
- [ ] **P3.3** Tamper/Evasion engine متسلسل: تعليقات، case randomization، بدائل مسافات، `%uXXXX`, chunked, HPP
- [ ] **P3.4** WAF pre-flight: طلب سليم → استنتاج WAF من الرد → اختيار بروفايل التمبير أوتوماتيك
- [ ] **P3.5** Crawler: BFS بعمق محدود + `robots.txt` + `sitemap.xml` + endpoints من الـ JS + OpenAPI/Swagger
- [ ] **P3.6** Injection points كاملة: query / form / JSON paths / cookie / headers / multipart
- [ ] **P3.7** OOB حقيقي: callback listener مدمج (DNS/HTTP) + توكنات ربط
- [ ] **P3.8** Checkpoint/Resume + findings في SQLite + `--batch` multi-target
- [ ] **P3.9** اختبار: هدف خلف WAF بسيط (mod_security-style filter) → البايلودات تعدّي.

---

### P4 — المميزات اللي تفرّقها عن sqlmap (Differentiators)
**البرانش:** `feat/p4-differentiators`
**معيار القبول:** تقرير CI-ready + دعم سطح هجوم حديث.

- [ ] **P4.1** SARIF export → GitHub Code Scanning + HTML report
- [ ] **P4.2** `curl` command جاهز للتكرار جوه كل finding
- [ ] **P4.3** Config file (YAML) + profiles: `quick` / `deep` / `stealth` / `authenticated`
- [ ] **P4.4** GraphQL support (فيكتورز على query/variables) — sqlmap مش بيدعمه
- [ ] **P4.5** HTTP/2 أصلي
- [ ] **P4.6** Plugin/vector architecture قابلة للتوسعة من غير ما نلمس الـ core
- [ ] **P4.7** Progress bar + `--quiet`/`--verbose` + structured logs
- [ ] **P4.8** Test harness كامل + TP/FP dashboard (DVWA / Juice Shop / WebGoat)

---

## 4. سجل التنفيذ (Changelog)

| التاريخ | المرحلة | الملفات | نتيجة الاختبار | Commit |
|---|---|---|---|---|
| 2026-12-31 | Baseline | — | 15 findings / 2 صحيح / build OK | `d58a04b` |
| 2026-12-31 | **P0** | `scanner/confirm.go` (جديد) · `diff.go` · `scanner.go` · `report.go` · `main.go` · `utils/types.go` · `proxy/proxy.go` · `confirm_test.go` · `proxy_test.go` | **2 findings** (Error-Based 0.95 + Boolean 0.90) · `go vet` نظيف · `go test ./...` أخضر · 10 من 15 مرفوضة (signature-only) · 4 variants اتمدموا | `b8f57ec` `012a276` `fac7622` `dd39535` `507fb98` `8ae5599` `0db9118` `10e5a75` `282d67d` |

### نتيجة P0 (مؤكدة بالتجربة)
```
قبل: 15 findings (Critical 2 / High 13) — 2 صح + ~8 FP + 4 مكرر
بعد:  2 findings (High 2) — Error-Based (conf 0.95, 4 variants) + Boolean (conf 0.90)
      SCAN_EXIT=1 · go build OK · go vet OK · go test ./... ok (proxy/scanner)
      remote clone → go build + go test: OK
```

### اكتشافات أثناء التنفيذ (تحديث للخطة)
- **GitHub plugin ما بيعملش branch جديد** (`404 Branch not found`) → الرفع الحالي على `main` كوميت لكل ملف. لو عايز برانشات، لازم تتعمل من الـ UI أو بتوكن git.
- **اسم الفيكتور بعد الدمج**: لازم نستخدم `vectorPriority` عشان الـ finding المدمج يتسمّى بالفيكتور الأعلى وصفاً (كان بيطلع "Polyglot SQLi" بدل "Error-Based").
- **تسريب بيانات الاعتماد**: `ParseConnectionString` كان بيطبع `creds` في رسالة الخطأ → اتصلّح بـ `MaskConnectionString`.
- **`pct()`**: كانت `%.1f%%` على نسبة 0..1 → بقت `f*100`.
- **الـ Gate بيحتاج Control Request**: بصمات DB الموجودة في الصفحة النضيفة (زي `X-Powered-By`) مش تتحسب دليل على البايلود.

---

## 5. ملاحظات بيئة الاختبار

- السيرفر المحلي: `/workspace/testsrv/main.go` — بيتشغل بـ `setsid nohup ./srv &` (أي بروسيس عادي بيتقتل بين الأوامر).
- البناء:
  ```bash
  export GOROOT=/usr/local/gotmp/usr/lib/go-1.22
  export PATH=$GOROOT/bin:$PATH
  export GOPATH=/root/go
  cd /workspace/toran_map_v2 && go build -o /workspace/toran_map .
  ```
- تشغيل الفحص المرجعي:
  ```bash
  /workspace/toran_map -u "http://127.0.0.1:8080/item.php?id=1" -c 4 -timeout 8 \
    -o /workspace/scan_report.json -md /workspace/scan_report.md
  ```
- **`dpkg` لسه معطوب** → أي `apt-get install` محتاج `--reinstall` أو فك الحزمة يدوي بـ `dpkg-deb -x`.

---

## 6. اللي محتاج موافقتك عليه

- [x] تأكيد إني أبدأ بـ **P0** على برانش `fix/p0-precision` (هو اللي بيرفع الدقة من 53% لـ ~100%).
- [ ] لو عندك أفضليات تانية (مثلاً P1 قبل P0) — قول وأعدّل الترتيب.
- [ ] إعداد الـ proxy: تفضّل env variable اسمه ايه؟ (`TORAN_PROXY` / `SSH_PROXY_LIST` / ملف `~/.toran/proxies.yaml`)
- [ ] هل نبدأ **P1** (التحكم في الريكوست) ولا **P2** (المحرك الإحصائي)؟