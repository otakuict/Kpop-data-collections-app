# BIAS — K-pop image archive

K3s/Argo CD onboarding and the one-hostname `/backoffice/` route are described in [docs/GITOPS.md](docs/GITOPS.md). The production manifests start with zero replicas until the administrator Secret, SQLite PVC, and images are checked.

เว็บ gallery พร้อม API และ back-office ใน monorepo เดียว ใช้ Svelte 5 + Vite, Go/Gin, SQLite และ Docker โดย SQLite เก็บทั้ง metadata และรูป preview แบบ BLOB

## พัฒนาด้วย Docker (live reload)

```sh
./scripts/init-local.sh
docker compose up -d --build
```

`compose.yaml` เป็นโหมดพัฒนา: bind mount โค้ดของทั้ง 3 ส่วนจากเครื่องเข้า container โดย frontend/back-office ใช้ Vite HMR และ backend ใช้ [Air](https://github.com/air-verse/air) rebuild/restart อัตโนมัติเมื่อแก้ `.go`, `go.mod`, `go.sum` มี polling สำหรับ file changes บน macOS/Docker

หลังเปิดครั้งแรก แก้โค้ดแล้วเห็นผลได้เลย ไม่ต้อง build Docker image ใหม่ Dependencies ของ Node และ Go อยู่ใน volumes แยกจาก `node_modules` บนเครื่อง ถ้าเปลี่ยน `package.json` หรือ lockfile ให้ใช้ `docker compose restart frontend backoffice` เพื่อติดตั้ง dependencies ใหม่

Build แบบ nginx/production ใช้:

```sh
docker compose -f compose.build.yaml up -d --build
```

ถ้าเครื่องมี Compose แบบ standalone ให้ใช้ `docker-compose` แทน `docker compose` ทุกคำสั่ง

- Gallery: http://localhost:5173
- Back-office: http://localhost:5174
- API health: http://localhost:8080/api/health

เข้า back-office ด้วยค่า `ADMIN_TOKEN` ใน `.env` ซึ่งสคริปต์สร้างแบบสุ่มให้ ค่านี้ใช้เฉพาะฝั่ง server หลัง sign in ระบบแลกเป็น JWT อายุ 24 ชั่วโมงและเก็บ JWT ใน `sessionStorage` ของแท็บนั้น จึง refresh ได้โดยไม่ต้อง sign in ใหม่; sign out จะล้าง JWT และเมื่อหมดอายุต้อง sign in ใหม่ `.env` ไม่ถูก commit หรือใส่ Docker image

API เป็นผู้เขียน SQLite เพียง service เดียว ข้อมูลอยู่ใน named volume `gallery-data` และคงอยู่หลัง restart/rebuild ใช้ `docker compose down` เพื่อหยุดโดยเก็บข้อมูลไว้

ตรวจปัญหา HTTP จาก log ของ backend ด้วย `docker compose logs -f backend` (release ใช้ `docker compose -f compose.release.yaml logs -f backend`) แต่ละคำขอขาเข้ามี `http.in.request` และ `http.in.response` พร้อม `X-Request-ID`, method, route, status และเวลา; คำขอไปยังแหล่งข้อมูลภายนอกมี `http.out.request`, `http.out.response` หรือ `http.out.error` โดยใช้ ID เดียวกันเมื่อเริ่มจาก API ส่วน `http.handler.error` แสดงสาเหตุของข้อผิดพลาดจาก handler Log ไม่บันทึก query string, headers หรือ body

## Gallery และ back-office

หัวข้อ The collection และจำนวนชุดเหนือแถบศิลปินถูกแทนด้วยแถบตัวกรอง ใช้ **Ribbon** เพื่อเลือก NEW / SELECTIVE / WISH LIST / NO TRADE จากค่า Card appearance ที่ตั้งไว้ใน back-office โดยใช้ร่วมกับศิลปิน, search, วันที่ และทั้งมุมมองการ์ด/ตารางได้ ตัวเลือกอยู่ใน URL (`ribbon=new`, `ribbon=selective`, `ribbon=wishlist`, `ribbon=noTrade`) และยังใช้เมื่อโหลดรายการเพิ่ม

Gallery ใช้ธีม dark blueและตัวกรองขนาด 12–16px อ่านข้อมูลจาก API และรองรับค้นหาชื่อ/กลุ่ม/source, filter กลุ่มและช่วงวันที่, เรียงล่าสุด/เก่าสุด/ชื่อ, group ตามศิลปินหรือวันที่, lazy load ทีละ 24 ชุดเมื่อเลื่อนใกล้ท้ายรายการ (ไม่มีปุ่มเปลี่ยนหน้า), carousel บนแต่ละ card (แถบกึ่งกลางด้านล่างรูป กดค้างแล้วลากซ้าย/ขวาด้วยเมาส์หรือ touch; รองรับ ArrowLeft/ArrowRight และ Home/End เมื่อ focus ที่แถบ) และ dialog รายละเอียดพร้อมรูปและลิงก์ example post Filter อยู่ใน URL เพื่อแชร์มุมมองได้

ปุ่มมุมมองข้างแถบศิลปินสลับการ์ดกับตารางคล้าย Google Sheet ตารางแสดง SET_ID, วันที่, รูปย่อ/ชื่อชุด, ศิลปิน, shop/source, จำนวนรูป, example และ notes; เลื่อนแนวนอนเพื่อดูคอลัมน์ทั้งหมด กดชื่อชุดเพื่อเปิดรายละเอียด ทั้งสองมุมมองใช้ filter/group/sort และ lazy load เดียวกัน โดยไม่ล้างชุดที่โหลดแล้วเมื่อสลับ มุมมองตารางอยู่ใน URL (`view=table`)

ครั้งแรกมี short guide ภาษาอังกฤษ 3 ขั้นพร้อมตัวอย่างเคลื่อนไหว: มุมมอง, filter, การเปิด/เลื่อนรูปและโหลดเพิ่ม ติ๊ก **Don't show it again** แล้วปิดเพื่อจำค่าใน browser นี้ เปิดดูซ้ำได้จากปุ่ม **?** ข้างปุ่มมุมมอง และเอาติ๊กออกเพื่อให้แสดงเมื่อเข้าครั้งถัดไป รองรับ Escape และลด animation ตาม reduced-motion ของระบบ

ส่วน Contact บนหน้าแรกแสดง [Ganknow @OtakuICETEA](https://ganknow.com/OtakuICETEA) และ [Telegram @madaomg](https://t.me/madaomg) โดยเปิดลิงก์ในแท็บใหม่

ป้าย group บนการ์ดใช้ขนาด 12px (11px บนจอแคบ) เท่าป้าย shop พร้อมพื้นหลังน้ำเงิน ตัวอักษรสว่าง และขึ้นบรรทัดใหม่เมื่อชื่อยาว ป้าย source/shop บนการ์ดและหน้ารายละเอียดขยายขนาดพร้อมสีพื้นหลังประจำร้าน (ชื่อร้านเดิมใช้สีเดิม รวม alias `datacoffeeshop (?)`) การ์ดบน desktop ลอยขึ้น เอียงตามเมาส์ และมีแสง sheen โดยคืนตำแหน่งเมื่อออกจากการ์ด การลาก carousel จะพักการเอียงทันที; touchscreen และ reduced motion แสดงการ์ดนิ่ง

Back-office เพิ่มและแก้ไข set ด้วยมือ, แสดง `set_id` ในตารางและ editor, อัปโหลด JPEG/PNG/GIF/WebP ให้แต่ละชุดมี 2–5 รูปที่ไม่ซ้ำกัน (ไม่เกิน 15 MiB/รูป), import Google Sheet ที่อ่านได้โดยไม่ต้อง sign in หรือ CSV export และสั่ง extract/retry preview ที่ยังขาดได้ รูปจะตรวจชนิดและจำนวน pixel แล้วปรับขนาดไม่เกิน 1200 pixels ต่อด้านก่อนเก็บใน SQLite; JPEG จาก public source ที่มีขนาดไม่เกิน 1 MiB และไม่ต้องหมุนจะเก็บต้นฉบับไว้เพื่อรักษาคุณภาพ รูปอื่นเข้ารหัสเป็น JPEG คุณภาพ 90

ปุ่มถังขยะแต่ละแถวใน back-office เปิด modal ยืนยันชื่อชุดและ set_id กด Cancel หรือ Escape เพื่อยกเลิกได้ กด **Delete image set** เพื่อลบ record พร้อมรูปที่เก็บไว้ถาวร แล้วรีเฟรชรายการและสถิติ การลบไม่ลบแถวใน Google Sheet; การ import แถวเดิมอีกครั้งอาจสร้าง record กลับมา

ชุดที่นำเข้าหรือชุดเดิมซึ่งยังมี 0–1 รูปจะคง metadata ไว้และแสดง `needs 2+` จนเติมรูปได้ครบ API จำกัดสูงสุด 5 รูปต่อชุดทั้งจาก upload และ extraction การอัปโหลดที่ทำให้เกิน 5 หรือยังมีไม่ถึง 2 รูปจะยกเลิกทั้ง batch โดยตรวจจาก hash ของรูปจริง

CSV template ดาวน์โหลดได้จากหน้า Import & previews หรือไฟล์ `backoffice/public/template.csv`:

```csv
ID,Date,Name,GROUP,Source,Example,REMARK
set-001,260915,260915 Karina,aespa,kdatastudio,https://ganknow.com/post/5ddbab87-f0f2-404a-89a9-eb2f897aad61,Example
```

`ID` ไม่บังคับ แต่ช่วยให้เปลี่ยนชื่อ/กลุ่ม/วันที่แล้วอัปเดต record เดิมได้ ถ้าไม่มี ID ใช้ source sheet + กลุ่ม + วันที่ดิบ + ชื่อเป็น identity พร้อม occurrence สำหรับแถวซ้ำ วันที่รองรับ YYMMDD หรือ YYYY-MM-DD; blank/0 เป็น unknown และวันที่ผิดจะมี warning ทุกคอลัมน์ต้นฉบับถูกเก็บไว้

กด **Scan Google Sheet & import** จากหน้าหลัก back-office หรือเลือก CSV ใน Import & previews เพื่อแสดง modal ผลสแกนก่อนบันทึก: ชุดใหม่, metadata ที่เปลี่ยนพร้อมค่าก่อน/หลัง, จำนวนแถวเดิม และจำนวนชุดที่จะดึงรูป เลือก **Keep existing images** (ค่าเริ่มต้น) เพื่อเก็บรูปเก่าเมื่อ Example เปลี่ยน หรือ **Replace from new Example** เพื่อลบรูปเก่าและดึงใหม่; preview จะคำนวณจำนวนชุดที่จะดึงใหม่ตามตัวเลือก กด Cancel จะไม่เปลี่ยนข้อมูล กด **OK — Update** จะนำเข้า CSV snapshot ที่ตรวจไว้และดึงรูปตามตัวเลือก เปิดแท็บนี้ไว้ระหว่างดึง; ถ้า Stop หรือพบ cooldown จะมีปุ่ม Continue imported previews สำหรับรายการที่เหลือในแท็บนี้

Import ซ้ำไม่เพิ่ม record ซ้ำใน identity เดิม อัปเดต metadata ของแถวที่ตรงกันและคง manual records ไว้ ไม่ลบ record ที่หายไปจาก Sheet ค่าเริ่มต้นเก็บรูปเดิมไว้แม้ Example เปลี่ยน; ตัวเลือก Replace จะลบรูปเดิมทันที แล้วพยายามดึงจาก Example ใหม่ หากดึงไม่สำเร็จรูปเก่าจะไม่กลับมา หากไม่ได้เปิด writeback การแก้ record ที่มาจาก Sheet ด้วยมืออาจถูก import ครั้งถัดไปเขียนทับ; ใช้ Sheet เป็นต้นฉบับสำหรับ record นั้น

การเขียนกลับ Google Sheet จาก back-office: แชร์ Sheet ให้ service account เป็น Editor แล้ว deploy backend และ backoffice เวอร์ชันนี้ จากนั้นเข้า Backoffice > Import & previews > Connect your Sheet เลือกไฟล์ JSON key จากเครื่องและกด Save credential API แอดมินจะตรวจรูปแบบและเข้ารหัส key ในตาราง sheet_credentials ของ SQLite บน volume เดิม หลังอัปโหลดให้ restart backend Pod ด้วย sudo k3s kubectl -n bias-archive rollout restart deployment/bias-archive-backend (หรือ restart backend container ถ้าใช้ Compose) เมื่อ backend เริ่มใหม่จะอ่าน credential จาก SQLite และเปิด Sheet sync ตรวจสถานะใน Backoffice ว่า active ไม่ต้องใส่ key ใน GitHub Secret, Git, Docker image หรือ Kubernetes manifest เก็บ ADMIN_TOKEN เดิมให้คงที่เพื่อถอดรหัสข้อมูลหลัง restart และสำรอง SQLite พร้อม token แยกจากกัน


เมื่อเปิด writeback การแก้ metadata ของ **set ที่ import จาก Sheet นั้น** ใน back-office จะอัปเดตเฉพาะเซลล์ Date, Name, GROUP, Source, Example และ REMARK ที่เปลี่ยนไป ก่อนเขียน ระบบตรวจว่าแถวใน Sheet ยังตรงกับ snapshot ที่ import ไว้ หากมีคนแก้ metadata บน Sheet ก่อน ให้ import ใหม่แล้วลองอีกครั้ง ระบบรักษา identity ใหม่ใน SQLite หลังเปลี่ยนชื่อ/กลุ่ม/วันที่ เพื่อให้ import รอบต่อไปไม่เพิ่มรายการซ้ำ

การเพิ่ม set ใหม่จาก back-office ใช้ **Set date** (วันที่ถ่าย) และ **Name** สร้างค่า Name ใน Sheet เป็น `YYMMDD Name` เช่น `261021 Sana` ส่วนคอลัมน์ Date เป็นวันที่เพิ่มรายการตามเวลาไทย ถ้ามีกลุ่มอยู่แล้วจะแทรกในกลุ่มตาม Set date ใหม่สุดอยู่บน; ถ้าไม่มีกลุ่มจะเพิ่มใต้แถวสุดท้าย ตัวอย่าง: `TWICE / 2026-10-21 / Sana` จะแทรกก่อน TWICE `261004` ที่แถว 202 ของ Sheet ณ วันที่ตรวจสอบ (แถวจริงอาจเปลี่ยนเมื่อมีการแก้ Sheet) ระบบเขียน Source, Example และ REMARK ลงคอลัมน์ตาม header พร้อมคัดลอกรูปแบบและ validation จากแถวใกล้เคียง ริบบอนที่ติ๊กจะเขียนทับ Notes/REMARK ด้วยชื่อริบบอนที่เลือก และ Source มีรายการให้เลือกจากข้อมูลที่มีอยู่ หากไม่มี credentials การเพิ่มจะบันทึกใน SQLite เท่านั้น

## ข้อมูลเริ่มต้น

ใช้ข้อมูลทั้งหมดจาก [Google Sheet ที่ให้มา](https://docs.google.com/spreadsheets/d/1z45mKRtLvTZth8b-uhqkMyjzxVtHI8b7YVcySQVeEkg/edit?gid=0) export เมื่อ 6 ตุลาคม 2026 โดยไม่ใช้ filtered view ที่ติดมากับ URL:

- `data/source.csv`: snapshot ต้นฉบับ 165 data rows, 31 กลุ่ม หัวตารางจริงอยู่แถวที่ 4
- `data/seed.sqlite`: metadata ทุกแถวและ preview จริงที่ดาวน์โหลดได้ ไม่ต้องต่อ Google ตอนเปิดระบบครั้งแรก
- seed ล่าสุด: 550 preview records, 116 ชุดมีครบ 2–5 รูป (4 ชุดมี 2 รูป, 6 ชุดมี 3 รูป, 7 ชุดมี 4 รูป, 99 ชุดมี 5 รูป), 1 ชุดมีเพียง 1 รูป และ 48 ชุดยังไม่มีรูป โดย 37 แถวไม่มี public example URL; รอบล่าสุดเติมกลุ่มที่เดิมมี 2 รูปครบทั้ง 113 ชุด เพิ่ม 310 รูป และ 109 ชุดเพิ่มเป็น 3–5 รูป ดู `docs/IMAGE_FETCH_PROGRESS.log` และ `docs/IMAGE_FETCH_TWO_TO_FIVE_2026_10_07.json`
- รายงานการเติมรูปและเวลาพัก Gank: `docs/IMAGE_IMPORT_REPORT.json`

เก็บแถวที่ไม่มีรูปไว้ครบโดยแสดง “Preview unavailable” ไม่สร้างรูปสมมติ ตัวดึงรูปอ่าน Open Graph/twitter image และ URL ของ post media ใน Nuxt HTML ของ Gank หรือ product covers ในข้อมูล Inertia ของ Gumroad (อ่านเป็นข้อมูล ไม่ execute JavaScript) และตัด suffix social-card crop ของ Gank ที่พบว่า 404 เพื่อใช้ URL ต้นฉบับ เก็บลิงก์รูปต้นทางไว้กับแต่ละ BLOB

ต้นทางอาจลบโพสต์, ต้อง sign in หรือ rate limit ทำให้จำนวน preview ที่ดึงได้เปลี่ยนแปลงได้ มีการเว้นระยะคำขอต่อ host และแสดงเหตุผลที่ back-office; อัปโหลดรูปเองหรือ retry เมื่อโพสต์กลับมาอ่านได้

Refresh seed แบบ offline สำหรับ release ใหม่ (ต้องมี Go 1.25+ และ network):

```sh
./scripts/refresh-seed.sh
python3 scripts/verify-seed.py
```

Seed copy เกิดเฉพาะตอนยังไม่มี runtime database; refresh seed ไม่เขียนทับ volume ของระบบที่ใช้งานอยู่ ให้ import ผ่าน back-office เพื่ออัปเดต runtime data

หลัง deploy backend ใหม่ รูปที่เก็บไว้ก่อนหน้านี้ยังเป็นไฟล์เดิม รีเฟรชรูปเดียวจาก public source โดยรักษา image ID และเปลี่ยน cache URL ตาม hash ใหม่: `cd backend && go run ./cmd/server -db ../data/gallery.sqlite -refresh-image 660` (ใช้ path ของ runtime database จริง; คำสั่งนี้ส่ง request ไปยัง source และเคารพ rate limit/cooldown)
สำหรับรูป Google เดิมที่ยังเล็กกว่า 1024 pixels ใช้ `-refresh-small-google-images` กับ runtime database เดียวกันเพื่อรีเฟรชทั้งชุด คำสั่งหยุดเมื่อ source ตอบ cooldown/rate limit; รันซ้ำหลังหมด cooldown ได้ เพราะรูปที่รีเฟรชเป็น 1024 pixels แล้วจะถูกข้าม

Backend จะเขียน log `process.finished` เมื่อแต่ละขั้นเสร็จ ตั้งแต่ค้นหา/แนะนำลิงก์ (`find_links`, `filter_links`, `recommend_link`), อ่านลิงก์ที่เลือก (`select_link`), ดึงหน้า/API และหา URL รูป จนดาวน์โหลด (`image_download`), แปลงรูป (`image_normalize`), บันทึก (`image_save`) พร้อมเวลารวมต่อรูป (`image_total`) และต่อชุด (`extract_total`) แต่ละบรรทัดมี `id` ของ request, `set`, ลำดับ `image` (เริ่มจาก 1 ในการดึงครั้งนั้น; 0 คือขั้นระดับชุด), `status`, `error` และ `duration_seconds` เป็นวินาทีทศนิยม 3 ตำแหน่ง เวลาดึงข้อมูลรวมเวลารอ rate limit และหากมี cache จะวัดเวลาอ่าน cache ขั้นรวมครอบคลุมขั้นย่อย จึงไม่ควรนำเวลาทุกบรรทัดมาบวกกัน

## Image grabber ภายใน

ตั้ง `GANK_IMAGE_GRABBER_URL` เป็น API root ของ image-grabber เพื่อให้การดึงรูปจาก Gank ทั้ง post และ service เรียก `GET /api/extract?url=...` ผ่าน service ภายใน Kubernetes:

```env
GANK_IMAGE_GRABBER_URL=http://gank-image-grabber.gank.svc.cluster.local:3006
```

Compose ที่เรียกแอปซึ่งเปิด port บนเครื่อง host ใช้ `http://host.docker.internal:3006`; backend ที่รันตรงบนเครื่องใช้ `http://127.0.0.1:3006` หากปล่อยว่างจะใช้ตัวดึงเดิม เมื่อกำหนด service แล้วแต่ service ล่ม/คืนผลผิด จะเก็บ error และรูปเดิมไว้ โดยไม่ส่งคำขอ Gank ซ้ำผ่านตัวดึงเดิม ไม่มีการ cache รายการ signed URL จาก grabber ไว้ 7 วัน

เลือก `renderedUrl` ก่อน แล้วใช้ `originalUrl` หรือ `thumbUrl` หากลิงก์ก่อนหน้าไม่รองรับ สำหรับ Google ขอ `=s1200` ให้ตรงขนาดสูงสุดของ gallery เพื่อไม่ใช้ preview ปริยาย 512 px และไม่ต้องโหลดต้นฉบับเต็ม ผลลองรูปจริง 2 รูปได้ 111–121 KB ที่ 800×1200 เทียบกับต้นฉบับ 610–716 KB ที่ 1485×2228 ส่วนตัวอย่าง media.ganknow.com ทั้งสามฟิลด์เป็น URL เดียวกัน ดูผลวัดใน `docs/IMAGE_GRABBER_COMPARISON.json` Signed R2 URLs ใช้ URL เดิมครบทั้ง query โดยไม่แก้ลายเซ็น

ขั้น `image_grabber` มี `duration_seconds` ใน log เช่นเดียวกับขั้นดาวน์โหลด/แปลง/บันทึกรูป ทดสอบ client ผ่าน HTTP จำลองได้ด้วย `postman/simulations/image-grabber.sim.yaml` และคำสั่งใน context ข้างไฟล์นั้น

## ดึงรูปเพิ่มและ Gank rate limit

```sh
# ใช้ API ของ stack ที่เปิดอยู่ อ่าน token จาก .env โดยไม่แสดง token ใน log
node scripts/fill-images.mjs --target=2
# เติมเฉพาะชุดให้มากขึ้น โดยไม่เกิน 5 รูป
node scripts/fill-images.mjs --set-id=1 --target=5
# บันทึกข้อมูลและรูปที่เติมแล้วเป็น seed สำหรับการติดตั้งใหม่
./scripts/export-seed.sh
```

ตัวดึงทำคำขอ Gank ทีละคำขอและเว้นอย่างน้อย 20 วินาทีหลังคำขอก่อนหน้าจบ โดยหน้าเว็บและ API ของ `ganknow.com` ใช้ช่วงรอร่วมกัน ส่วน `media.ganknow.com` แยกคิวไฟล์รูปและเว้นการเริ่มคำขออย่างน้อย 1 วินาทีต่อ host แอปไม่มีเพดานคำขอต่อวันแล้ว แต่ยังใช้ SQLite เก็บเวลารอ, lease และ cooldown จึงไม่ reset เมื่อ Air/Docker restart ฐานข้อมูลเดิมจะล้างเฉพาะช่วงพักที่เกิดจากเพดานของแอปเองเมื่อเปิด backend ใหม่

เมื่อเจอ HTTP 429 จะพักอย่างน้อย 1 ชั่วโมง; HTTP 403 หรือ Cloudflare challenge จะพักอย่างน้อย 24 ชั่วโมง ถ้า `Retry-After` นานกว่านั้นจะใช้เวลาของ source ทั้ง back-office และ CLI หยุด batch ทันที ไม่ retry อัตโนมัติขณะพัก พฤติกรรม `Retry-After` อ้างอิง [Cloudflare HTTP 429 documentation](https://developers.cloudflare.com/support/troubleshooting/http-status-codes/4xx-client-error/error-429/)

HTML ของโพสต์ cache ไว้ 7 วัน และไม่ดาวน์โหลด URL รูปที่มีอยู่แล้วในชุด การ browse รูปทั้งหมดอ่านจาก SQLite จึงไม่สร้าง traffic ไป Gank หากโพสต์ไม่มีรูปสาธารณะครบ 2 รูป ต้องเติมด้วย upload หรือเปลี่ยน example link ใน back-office

`GET /api/admin/ingestion` แสดงช่วงห่างระหว่างคำขอและเวลาพัก `scripts/refresh-seed.sh` รักษารูปเดิมและอัปเดต metadata เท่านั้น การดึงรูปใหม่ต้องผ่าน API เพื่อใช้นโยบายการเว้นระยะและ cooldown ของ volume เดิม Script เขียนรายงานเริ่มต้นที่ `/tmp/bias-image-fill-report.json`; ใช้ `--report=<path>` เปลี่ยนตำแหน่งได้

## โครงสร้างและ API

```text
frontend/                 Svelte gallery + nginx + Dockerfile
backoffice/               Svelte administration + template + nginx + Dockerfile
backend/cmd/server/       Configuration, seed CLI, graceful shutdown
backend/internal/gallery/ Metadata/store, import, safe media fetch, Gin routes
data/                     Source snapshot + SQLite seed
.github/workflows/        CI/CD แยก frontend/backend/backoffice และ browser integration
docs/design/              สอง design candidates, cross-judge และแบบที่เลือก
```

| Endpoint | ใช้งาน |
|---|---|
| `GET /api/sets?q=&group=&ribbon=&from=&to=&sort=&page=&limit=` | รายการและ pagination; limit 1–200 |
| `GET /api/sets/:id` | รายละเอียด set และ local image URLs |
| `GET /api/facets` | กลุ่มและจำนวนชุด/preview |
| `GET /api/images/:id` | JPEG BLOB จาก SQLite |
| `GET /api/health` | Readiness ของ API + database |
| `POST /api/presence` | Consented heartbeat; requires `X-Gallery-Analytics-Consent: accepted`; otherwise clears the cookie and returns `204` without tracking |
| `DELETE /api/presence` | Clear the visitor cookie after rejection or expiry; returns `204` |
| `GET /api/admin/analytics?days=30` | Private usage dashboard: online, unique browsers, visits, observed duration, daily UTC totals and countries; `days` accepts 1 (today), 7, 30 or 90 |
| `GET /api/admin/ingestion` | Gank policy, remaining budget and cooldown |
| `POST /api/admin/session` | แลก `ADMIN_TOKEN` เป็น JWT อายุ 24 ชั่วโมง |
| `GET /api/admin/status` | ตรวจ bearer token หรือ JWT |
| `POST /api/admin/sets` / `PUT /api/admin/sets/:id` | เพิ่ม/แก้ไข metadata JSON |
| `DELETE /api/admin/sets/:id` | ลบ set พร้อมรูปที่เก็บไว้; สำเร็จ `200 {"deleted":true}`, ID ผิด `400`, ไม่พบ `404`, token ไม่ถูกต้อง `401` |
| `POST /api/admin/sets/:id/images` | Multipart field `images` |
| `POST /api/admin/sets/:id/extract` | Extract images up to 5 (`?target=2` for bulk filling) |
| `POST /api/admin/sets/:id/reload-images` | Re-fetch stored public images even when the set is full; fill open slots from the example URL |
| `POST /api/admin/import/preview` | JSON `sheetUrl` หรือ multipart CSV; dry-run report + exact CSV snapshot, ไม่บันทึกข้อมูล |
| `POST /api/admin/import` | JSON `sheetUrl` หรือ multipart `csv` + `sheetUrl` |

Admin endpoints ใช้ `Authorization: Bearer <JWT>` จาก back-office หรือ `Authorization: Bearer <ADMIN_TOKEN>` สำหรับการเรียก API โดยตรง Server ปฏิเสธ admin token ที่สั้นกว่า 24 ตัวอักษร Remote fetch รับเฉพาะ public HTTPS, ตรวจ DNS/IP และ redirect, ปฏิเสธ private/loopback/link-local/reserved addresses, จำกัดขนาด/เวลา/MIME/pixel Gallery และ back-office proxy `/api` ผ่าน Vite ในโหมดพัฒนาและ nginx ใน production จึงใช้ same-origin requests

## Usage dashboard

Sign in to the back office and choose **Usage dashboard** in the sidebar. The dashboard shows gallery usage and refreshes every 20 seconds while visible. Sidebar links also open Image sets and Import & previews; `#dashboard` opens the dashboard directly and survives refresh.

The gallery sends its heartbeat every 20 seconds while visible **only after analytics consent**. Each consenting browser is identified by a random, HttpOnly, SameSite cookie, shared by tabs. People means unique browser cookies in the selected period, not verified individuals. The cookie remains a browser-session cookie: closing the browser or clearing cookies can count the same person again. A gap of 60 seconds starts a new visit. Approximate duration is the time from the first to the last heartbeat in a visit; it excludes the offline timeout and longer idle gaps. A single-heartbeat visit has zero observed seconds. Daily buckets use UTC; a visit spanning midnight contributes to each day it overlaps, so daily counts need not sum to the period's unique count. Time is clipped to the selected range.

The initial banner offers Allow and Deny buttons, with Allow styled as the primary action and Deny kept clearly visible. Browsing works without acceptance. **Cookie settings** in the footer opens the privacy notice and lets visitors change their decision. The choice is saved in localStorage for 180 days, shared across tabs; unknown, expired or malformed preferences keep analytics off. With blocked storage, an explicit choice applies to the current page only. Withdrawal stops heartbeats and clears the visitor cookie; the online count can retain the last accepted heartbeat until its 60-second timeout. Counts cover consenting browsers only. The backend rejects heartbeats without the acceptance header, including requests from older gallery builds. Deploy the frontend and backend together.

Visits are stored in the existing SQLite volume and survive backend restarts. Records older than 90 days since the last heartbeat are deleted when a consented heartbeat is recorded or the dashboard is read. Prior consented visits remain after withdrawal until that retention cleanup. Backups and hosting request logs have separate retention policies. History begins after this feature is installed; older online counts cannot be recovered. Back-office activity does not send gallery heartbeats. No visitor IP addresses are stored and no external geolocation requests are made. `scripts/export-seed.sh` removes usage history from the exported seed; the running database keeps its history.

Country is optional and approximate. For an origin restricted to Cloudflare traffic, enable [Cloudflare IP Geolocation](https://developers.cloudflare.com/network/ip-geolocation/) and set `GALLERY_COUNTRY_HEADER=CF-IPCountry` on the backend (`.env` for Compose). Another trusted proxy may provide its own two-letter country header. The proxy must overwrite the header and prevent direct origin requests from supplying it. Header trust is disabled by default. Missing, invalid and unknown codes appear as **Unknown**; local development usually has no country data. Country is recorded when a visit starts; a returning browser can appear in more than one country's unique count. The charts use [Chart.js](https://www.chartjs.org/docs/latest/), bundled locally with the back office.

## Local development โดยไม่ใช้ Docker

ต้องมี Node 24.22.1 ขึ้นไปในสาย 24.x, Go 1.25+ และ C compiler สำหรับ SQLite CGO

`.nvmrc`, CI และ Docker ใช้ Node 24.22.1 ซึ่งแก้ช่องโหว่ใน [October 2026 security release](https://nodejs.org/en/blog/vulnerability/october-2026-security-releases) แล้ว Production images ใช้ nginx และ Go; Node ใช้เฉพาะ development, build, scripts และ tests หากมี development containers เดิม ให้ใช้ `docker compose pull frontend backoffice && docker compose up -d --no-deps frontend backoffice` เพื่อเปลี่ยน runtime

```sh
nvm install
nvm use
npm ci
./scripts/init-local.sh
# อ่าน ADMIN_TOKEN จาก .env แล้ว export ให้ process นี้
export ADMIN_TOKEN='<value from .env>'
# terminal 1, project root
(cd backend && DATABASE_PATH=../data/gallery.sqlite SEED_DATABASE=../data/seed.sqlite go run ./cmd/server)
# terminal 2
npm run dev --workspace frontend -- --port 5173
# terminal 3
npm run dev --workspace backoffice -- --port 5174
```

`API_PROXY` ปรับ target ของ Vite proxy ได้ ค่าเริ่มต้น `http://127.0.0.1:8080` ส่วนลิงก์ข้ามสอง apps ตั้งด้วย `VITE_BACKOFFICE_URL` และ `VITE_GALLERY_URL` ตอน build

## Verification

```sh
npm run check
npm test
npm run build
(cd backend && go test -race ./... && go vet ./...)
python3 scripts/verify-seed.py
```

Tests ตรวจ source fidelity/unknown dates/duplicate import/transaction rollback, ตัวเลือก keep/replace สำหรับรูปเดิม, safe URL/IP policy, admin auth, image upload+SQLite readback, gallery grouping และ timezone-independent dates

Browser acceptance ใช้ Compose อีก project เพื่อไม่แก้ข้อมูลจริง:

```sh
ADMIN_TOKEN=e2e-only-administrator-token-24chars GALLERY_PORT=5183 BACKOFFICE_PORT=5184 API_PORT=8180 \
  docker compose -f compose.build.yaml -p bias-archive-test up -d --build --wait
npx playwright install chromium
npx playwright test
# ล้างเฉพาะ volume ของ test project
ADMIN_TOKEN=e2e-only-administrator-token-24chars GALLERY_PORT=5183 BACKOFFICE_PORT=5184 API_PORT=8180 \
  docker compose -f compose.build.yaml -p bias-archive-test down -v
```

บนเครื่องที่มี Chrome อยู่แล้วใช้ `PLAYWRIGHT_CHROME_PATH='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome' npx playwright test` ได้ Tests เปิด gallery filter/group/detail/empty state และ back-office login/manual upload/CSV import ทั้ง desktop และ mobile

## GitHub CI/CD

`frontend.yml`, `backend.yml`, `backoffice.yml` เป็น workflow อิสระ แต่ละตัว verify → build/publish → deploy เฉพาะ service ของตัวเอง อิงรูปแบบ [workflow ของ gank-data-finder](https://github.com/otakuict/gank-data-finder/blob/main/.github/workflows/cicd.yml) Images อยู่บน Docker Hub:

- `<DOCKERHUB_USERNAME>/bias-archive-frontend`
- `<DOCKERHUB_USERNAME>/bias-archive-backoffice`
- `<DOCKERHUB_USERNAME>/bias-archive-backend`

Push/PR เข้า `main` จะ trigger เฉพาะ workflow ที่ตรงกับ path ของ service นั้น การเปลี่ยนไฟล์ร่วม เช่น lockfile, release compose หรือ deploy script อาจ trigger หลาย workflow PR ตรวจและ build โดยไม่ login/publish/deploy เมื่อเป็น `main` จะ push full commit SHA และ `latest` ของ service นั้น แล้ว deploy ด้วย SHA ตัวเอง จึงใช้คนละ SHA ระหว่าง services ได้

กด Actions → เลือก Frontend / Backend / Backoffice — CI and deploy → Run workflow → branch `main` เพื่อรัน service เดียวได้ Manual run จาก branch อื่นตรวจ/build เท่านั้น Workflow มี concurrency แยกตาม service/ref จึงไม่ยกเลิก pending deploy ของ service อื่น

`integration.yml` เป็น browser acceptance ทั้ง stack ที่รันแยกบน GitHub-hosted runner ไม่มี job publish/deploy และไม่ได้เป็น dependency ของสาม pipeline เพื่อให้แต่ละ service deploy ได้อิสระ

Dockerfile ทั้งสามใช้ multi-stage: Node → nginx สำหรับสองเว็บ และ Go → Debian slim สำหรับ API Runtime image ไม่รวม compiler/Node build dependencies; healthcheck ของเว็บตรวจ API ผ่าน nginx และ backend ตรวจ database readiness `ADMIN_TOKEN` รับตอนเริ่ม container เท่านั้น ส่วน `VITE_*` เป็น URL สาธารณะซึ่งฝังใน JavaScript ตอน build

### ตั้งค่า GitHub ก่อนใช้งาน

Repository variables:

- `DOCKERHUB_USERNAME` — บัญชีเจ้าของทั้งสาม Docker Hub repositories
- `VITE_GALLERY_URL`, `VITE_BACKOFFICE_URL` — URL HTTPS สาธารณะของสองเว็บ ต้องตั้งก่อน publish บน `main`; PR ใช้ localhost ได้หากไม่มี variable

Repository secret:

- `DOCKERHUB_TOKEN` — Docker Hub access token ที่ push/pull images ได้ ใช้โดย image job

สร้าง GitHub Environment ชื่อ `production`, จำกัด deployment branch เป็น `main` และตั้ง:

- Secret `ADMIN_TOKEN` — token สุ่มอย่างน้อย 24 ตัวอักษร ใช้เฉพาะ deploy/runtime
- Secret `DOCKERHUB_TOKEN` — หากต้องการ credential สำหรับ deploy แยกจาก build ให้ใช้ token ที่ pull ได้ในบัญชีเดียวกัน; หากไม่ตั้งจะใช้ repository secret
- Optional variables `GALLERY_PORT`, `BACKOFFICE_PORT` — default 5173/5174
- Optional variable `DEPLOY_PROJECT_NAME` — default `otakuict-data-gallery` ซึ่งตรงกับชื่อ project เดิมของ release compose ใน checkout นี้ หากระบบเดิมใช้ `-p` หรือ `COMPOSE_PROJECT_NAME` ให้ตั้งชื่อนั้นเพื่อ reuse volume เดิม

อย่า override `DOCKERHUB_USERNAME` เป็นบัญชีอื่นใน Environment เพราะ image job ใช้ repository variable งานที่อ้าง Environment จะเข้าถึง secrets หลังผ่าน protection rules ตาม [GitHub documentation](https://docs.github.com/en/actions/how-tos/deploy/configure-and-manage-deployments/manage-environments)

ติดตั้ง self-hosted runner บน production host Linux x64 พร้อม Docker Engine, Compose v2 ที่รองรับ `up --wait` และ `flock` (แพ็กเกจ util-linux) ใส่ labels `self-hosted`, `linux`, `x64`, `production` และสิทธิ์เข้าถึง Docker socket เฉพาะ deploy job เท่านั้นที่ใช้ runner นี้ ส่วน PR/verify/build ใช้ GitHub-hosted runner

ใช้ self-hosted runner บน production host เดิม **1 ตัว** ได้ ทั้งสาม deploy jobs จะเข้าคิวรันทีละตัว Script ใช้ host lock ตาม Compose project ใน `$HOME/.local/state/bias-archive` เพิ่มเติมเพื่อป้องกันคำสั่ง deploy จาก user เดียวกันทำงานทับกัน ห้ามใช้ GitHub concurrency group ร่วมที่มี pending slot เดียว เพราะอาจยกเลิก deploy ของ service อื่นที่ยังรออยู่

Deploy job login โดยใช้ Docker config directory แยกใน runner temp แล้วเรียก `bash scripts/deploy-server.sh <service> "$SHA"` Script ตรวจ secret และ full SHA, ตั้ง image tag เฉพาะ service, pull เฉพาะ image นั้น แล้ว `up -d --no-deps --wait --wait-timeout 180 <service>` ไม่อ่าน `.env` ใน checkout ไม่เปลี่ยน container/image ของ service อื่น และไม่ลบ SQLite volume หาก pull ล้มเหลวจะไม่เริ่ม rollout; หาก healthcheck ล้มเหลว job จะ fail โดยไม่มี automatic rollback

ครั้งแรกให้รัน **Backend — CI and deploy** จน backend healthy ก่อน แล้วค่อยรัน **Frontend** และ **Backoffice** เพราะเว็บต้องมี backend ที่ทำงานอยู่ Script จะปฏิเสธ web deploy ก่อน pull หาก backend ยังไม่พร้อม หลัง bootstrap แล้ว deploy ทั้งสามแยกกันได้ตามปกติ nginx ของสองเว็บ resolve backend ผ่าน Docker DNS ใหม่เป็นระยะ จึงไม่ต้อง recreate เว็บเมื่อ backend เปลี่ยน IP

### Deploy หรือ rollback ด้วยมือ

บน host เดิมที่ login Docker Hub แล้ว ให้ export runtime configuration จาก secret store ของ host (ไม่ใส่ token จริงใน command history):

```sh
export DOCKERHUB_USERNAME='your-dockerhub-username'
# Export ADMIN_TOKEN from your host secret store; keep the same token on a rollback.
# Set DEPLOY_PROJECT_NAME to the existing Compose project if it differs from the default.
bash scripts/deploy-server.sh backend '<full SHA of the published backend image>'
bash scripts/deploy-server.sh frontend '<full SHA of the published frontend image>'
bash scripts/deploy-server.sh backoffice '<full SHA of the published backoffice image>'
```

เลือก service และ SHA ของ image ก่อนหน้าเพื่อ rollback เฉพาะ service นั้น การ rollback ไม่ rollback schema/data และ script ไม่ลบ volume ข้อมูล ระบบรองรับ backend replica เดียวต่อ SQLite volume Release compose bind สองเว็บที่ loopback สำหรับ reverse proxy/TLS และไม่เปิด backend port ภายนอก ต้องตั้ง reverse proxy/TLS บน host แยกต่างหาก

สำรอง SQLite ด้วย SQLite backup API (`.backup`) หรือหยุด backend ก่อน copy volume; ไม่ copy เฉพาะ main database ขณะที่ WAL กำลังถูกเขียน

เชื่อม finder และ TypeSafe เพื่อช่วยเลือกลิงก์ Example ในฟอร์มเพิ่มชุดภาพ: [การใช้งานและ runtime config](docs/FINDER.md)

## TeraBox private-drive update

รายละเอียด incoming/outgoing HTTP logs และการปิดบังข้อมูลล็อกอิน: [HTTP logging](docs/HTTP_LOGGING.md)

BO supports encrypted TeraBox browser sessions that can be added in TeraBox auth, a selectable 1–10-day folder scan (five days by default),
and an editable preview before saving through the existing Sheet/DB flow.
Korean names use KOROMAN and the backend artist catalog, with optional Jev
choice recommendations. See [setup, behavior and validation](docs/TERABOX.md).
