# Riset SEO dan GEO Dexotic Universal LMS

6 Desember 2026 · Audit pra-publikasi

## Ringkasan keputusan

Prioritas pertama adalah membuat homepage pemasaran yang menyajikan proposisi produk, tautan solusi, dan CTA dalam HTML awal untuk pengunjung anonim. Build yang diperiksa sudah mengembalikan HTTP 200, tetapi HTML awal belum berisi konten utama. Kampanye SEO atau GEO akan lebih mudah diuji setelah halaman publik tersebut tersedia secara konsisten.

Untuk akuisisi awal, hipotesis pasar saya adalah **Bahasa Indonesia dengan fokus LPK dan lembaga pelatihan**, diikuti perusahaan yang mengelola onboarding dan SOP lintas cabang. Alur batch, evaluasi, dan sertifikat cocok untuk menunjukkan cara kerja produk secara konkret. Halaman korporat dapat menguji kebutuhan berbeda melalui penugasan SOP, tenggat, dan laporan per cabang. Urutan ini adalah pilihan pemasaran berdasarkan kecocokan dengan PRD dan sampel hasil pencarian. PRD mencatat Indonesia dan bahasa sebagai asumsi yang perlu disahkan. [PRD](../PRD.md#1-executive-summary)

## Audit teknis web

Saya memulai build lokal yang sudah tersedia (`.next-final` dan `.next-live`), memeriksa HTTP dan HTML awal tanpa JavaScript, lalu membuka keduanya melalui Chromium headless untuk membaca DOM setelah JavaScript berjalan. Saya juga memeriksa implementasi dan mencari domain publik dengan nama produk. Domain produksi terverifikasi, data Search Console, trafik, volume kata kunci, dan performa perangkat pengguna belum tersedia untuk audit ini.

| Prioritas | Temuan | Keputusan yang disarankan |
| --- | --- | --- |
| P0 | Pada kedua build lokal, `/` merespons `200` tanpa H1 atau H2 produk dalam HTML awal. `MarketingScreen` menunggu `useScreenData`, yang memuat data dari efek di browser. Setelah JavaScript berjalan, demo menampilkan homepage sintetis dan build live lokal menampilkan `Live services are not configured`. Kode live saat ini juga belum melayani `ON-01`. [MarketingScreen](../apps/web/features/marketing/MarketingScreen.tsx#L16) · [useScreenData](../apps/web/lib/api/context.tsx#L239) · [runtime live](../apps/web/lib/api/runtime.live.ts#L161) | Sajikan copy pemasaran yang sudah disetujui, H1, dan tautan solusi dari server tanpa sesi atau port demo. Data bisnis dinamis tetap memakai kontrak Go yang ditinjau. Tambahkan CTA yang benar-benar menerima permintaan demo jika alurnya sudah tersedia. |
| P0 | Homepage demo dan `/auth/sign-in` tidak mengirim `noindex` pada kedua build yang diperiksa. `/dev/gallery` mengirim `noindex, nofollow`. Storefront demo `/s/:slug` memakai sesi demo aktif, sementara resolusi tenant anonim berdasarkan slug masih tercatat sebagai gap. [Gallery](../apps/web/app/dev/gallery/page.tsx#L4) · [Storefront](../apps/web/app/s/%5Bslug%5D/page.tsx#L3) | Proteksi preview internal di edge. Gunakan `noindex` untuk demo publik dan utilitas seperti sign-in, status, dan verifikasi bertoken. Dashboard dan data tenant tetap melalui autentikasi serta otorisasi Go. Jika memakai `noindex` pada halaman publik, crawler perlu bisa membaca direktifnya. [Google Search Central](https://developers.google.com/search/docs/crawling-indexing/block-indexing) |
| P1 | `/robots.txt` dan `/sitemap.xml` merespons `404` pada kedua build. Homepage tidak mengirim canonical, alternatif bahasa, atau gambar Open Graph. Metadata global berbahasa Inggris dan menyebut demo sintetis. [Root layout](../apps/web/app/layout.tsx#L31) | Setelah host publik disahkan, terbitkan sitemap berisi URL publik canonical yang layak diindeks. Gunakan canonical absolut yang sesuai dengan host dan bahasa, title dan description unik, serta gambar Open Graph untuk pratinjau tautan. |
| P1 | `/` tanpa cookie merespons `lang=en`, termasuk saat diminta dengan `Accept-Language: id-ID`. Cookie `lms.locale=id` mengubah `lang` menjadi `id`, tetapi meta description tetap Inggris. `/id` merespons `404`. [Locale server](../apps/web/lib/i18n/server.ts#L5) · [Default locale](../apps/web/lib/i18n/config.ts#L3) | Jika pasar Indonesia disahkan, jadikan `/` dan halaman solusi publik berbahasa Indonesia secara konsisten tanpa cookie. Tambahkan `/en/...` ketika terjemahan siap dan pasangkan URL setara dengan `hreflang` timbal balik serta tautan bahasa. [Google Search Central](https://developers.google.com/search/docs/specialty/international/managing-multi-regional-sites) |
| P1 | Homepage memuat enam sektor dalam tab. Deskripsi rinci tampil untuk sektor yang sedang dipilih dan belum memiliki URL solusi tersendiri. [Panel sektor](../apps/web/features/marketing/MarketingScreen.tsx#L285) | Berikan URL dan tautan HTML untuk sektor yang punya kebutuhan serta konten yang berbeda. Pertahankan tab sebagai elemen interaktif di landing page. |

Untuk katalog tenant, indeks hanya listing yang memang diterbitkan, bisa dibaca tanpa akun, dan memiliki URL canonical pada host tenant yang dipilih. Jika custom domain dan subpath menayangkan listing yang sama, pilih satu URL canonical atau alihkan URL alternatif sesuai kebijakan domain yang disetujui. Katalog tenant memerlukan data publik yang telah disahkan melalui Go, termasuk resolusi tenant anonim. [PRD](../PRD.md#L91) · [Kontrak alur storefront](../app-flow.md#L316)

## Benchmark pencarian Indonesia

Sampel pencarian menggunakan kelompok kata *LMS perusahaan*, *pelatihan karyawan lintas cabang*, *LMS lembaga pelatihan*, *LMS white-label Indonesia*, dan *LMS sekolah/CBT*. Perbandingan di bawah berasal dari halaman penyedia. Sampel ini bersifat kualitatif. Volume, kesulitan kata kunci, dan peringkat tetap belum diukur.

| Kelompok | Yang tampak di pasar | Peluang yang bisa diuji untuk Dexotic |
| --- | --- | --- |
| LPK dan training center | IJRA mempromosikan satu alur dari peserta, materi, dan batch hingga pembayaran dan sertifikat. Growclass menjual kursus dan tryout dengan domain sendiri. [IJRA](https://www.ijra.id/) · [Growclass](https://growclass.id/) | Tunjukkan alur satu batch dari pendaftaran hingga evaluasi dan verifikasi sertifikat. Buat contoh yang bisa diikuti oleh admin LPK, dengan batas fitur yang jelas. |
| Pelatihan karyawan | Talenta dan LinovHR sudah memasarkan onboarding, evaluasi, progres, dan sertifikat. Talenta juga menyasar pelatihan lintas cabang. [Talenta](https://www.talenta.co/fitur/manajemen-pelatihan-karyawan/) · [LinovHR](https://www.linovhr.com/learning-management-system/) | Uji pesan yang spesifik ke penugasan SOP berdasarkan tim dan pelaporan dengan akses supervisor per cabang. Gunakan contoh laporan yang sudah diverifikasi ketika tersedia. |
| White-label LMS | Growclass menjelaskan domain dan merek lembaga dalam bahasa yang langsung, dengan demo pengelola dan peserta. [Growclass](https://growclass.id/tentang/) | Jawab secara eksplisit apa yang termasuk branding web dan apa yang memerlukan add-on aplikasi, termasuk proses publikasi serta tanggung jawab akun toko. [PRD white-label](../PRD.md#L261) |
| Sekolah dan CBT | Pijar Sekolah menampilkan kebutuhan pembelajaran, CBT, dan e-rapor dalam satu penawaran. [Telkom](https://www.telkom.co.id/sites/berita/id_ID/news/telkom-dorong-pendidikan-digital-lewat-pijar-sekolah-2991) | Uji halaman sekolah setelah tersedia bukti alur kelas, penilaian, dan CBT untuk audiens sekolah. |

## Peta kata kunci dan halaman

Nama URL di bawah adalah usulan. Konfirmasi nama komersial sebelum menulis metadata produksi karena PRD masih menandai Dexotic Universal LMS sebagai nama kerja. [PRD](../PRD.md) Tetapkan satu halaman utama untuk setiap kelompok kebutuhan, lalu tautkan panduan yang relevan ke halaman solusi tersebut.

| Urutan | URL usulan | Kelompok kata kunci | Isi yang dibutuhkan |
| --- | --- | --- | --- |
| 1 | `/` | `Dexotic LMS`, `platform LMS untuk organisasi` | Posisi produk, siapa pengguna utamanya, tautan ke halaman solusi, dan CTA demo atau kontak yang sudah berfungsi. |
| 2 | `/solusi/lms-lembaga-pelatihan` | `LMS untuk LPK`, `aplikasi manajemen pelatihan`, `LMS training center` | Alur batch, trainer, peserta, asesmen, dan penerbitan sertifikat. |
| 3 | `/solusi/lms-perusahaan` | `LMS pelatihan karyawan`, `LMS onboarding karyawan`, `LMS perusahaan multi cabang` | Contoh onboarding atau pembaruan SOP, peran HR dan supervisor, dan contoh laporan per cabang. |
| 4 | `/panduan/checklist-memilih-lms-untuk-lpk` | `cara memilih LMS untuk LPK`, `checklist LMS lembaga pelatihan` | Checklist yang bisa dipakai saat menilai vendor dan contoh struktur satu batch pelatihan. |
| 5 | `/panduan/onboarding-sop-multi-cabang` | `cara melacak pelatihan SOP karyawan`, `template onboarding karyawan multi cabang` | Matriks penugasan, contoh tenggat dan kriteria penyelesaian, serta perbedaan akses HR dan supervisor. |
| 6 | `/fitur/lms-white-label` | `LMS white label Indonesia`, `LMS domain sendiri` | Branding web, kondisi dan cakupan add-on aplikasi, serta batas publikasi toko. Publikasikan sesuai kesiapan. |

Contoh draft halaman LPK untuk ditinjau ketika alurnya telah diverifikasi:

- **Title** — `LMS untuk LPK dan Lembaga Pelatihan | Dexotic`
- **H1** — `LMS untuk lembaga pelatihan`
- **Deskripsi** — `Pelajari bagaimana Dexotic LMS membantu lembaga pelatihan mengelola batch, peserta, evaluasi, dan sertifikat dalam satu workspace.`
- **Bukti di halaman** — satu alur batch yang lengkap dengan screenshot berlabel, contoh asesmen, serta cara memastikan sertifikat valid jika verifikasi tersedia.

## GEO dan bukti produk

- Buat paragraf pembuka yang menjawab siapa penggunanya, pekerjaan yang diselesaikan, dan syarat pemakaiannya. Gunakan nama produk yang konsisten, konteks untuk screenshot, tabel yang bisa dibaca sebagai teks, tanggal pembaruan, dan tautan langsung ke bukti. Google memilih tautan pendukung dari indeks pencarian dan menganjurkan konten yang memberi nilai dari keahlian langsung. `llms.txt` tidak diperlukan untuk fitur AI Google Search. [Panduan Google](https://developers.google.com/search/docs/fundamentals/ai-optimization-guide) · [Cara Google memilih sumber](https://developers.google.com/search/docs/fundamentals/gen-ai-attribution-factuality)
- Buat `/tentang` dan `/kontak` dengan identitas, alamat situs resmi, dan kanal kontak yang terverifikasi. Publikasikan contoh alur dari pilot yang disetujui atau dokumentasi yang bisa diperiksa. Labeli screenshot dan metrik sintetis sebagai ilustrasi. Harga, status integrasi, persetujuan toko, dan hasil pelanggan memerlukan bukti aktual.
- Izinkan `OAI-SearchBot` menjangkau halaman publik untuk visibilitas di ChatGPT Search apabila kebijakan perusahaan mengizinkan. Kebijakan `GPTBot` untuk pelatihan dikelola secara independen. Cek akses crawler di `robots.txt` dan lapisan CDN/WAF. Untuk Perplexity, cek `PerplexityBot` pada halaman yang sama. [Crawler OpenAI](https://developers.openai.com/api/docs/bots) · [Crawler Perplexity](https://docs.perplexity.ai/docs/resources/perplexity-crawlers)

## Pengujian dan pengukuran

**Sebelum publikasi.** Uji URL canonical publik dari sesi anonim tanpa cookie dan tanpa JavaScript. Pastikan respons `200` berisi H1, deskripsi produk, tautan HTML ke solusi, metadata yang cocok dengan bahasa halaman, dan CTA yang berfungsi setelah interaksi diaktifkan. Validasi sitemap terhadap daftar URL publik. Uji header dan robots pada browser serta crawler. Pastikan demo, autentikasi, verifikasi bertoken, dan dashboard mengikuti kebijakan akses serta indeks masing-masing. Catat hasil uji mobile dan, ketika data lapangan tersedia, gunakan target Core Web Vitals p75 LCP ≤2,5 detik, INP ≤200 ms, CLS ≤0,1. [Google Search Technical Requirements](https://developers.google.com/search/docs/essentials/technical) · [Web Vitals](https://web.dev/articles/vitals)

**Setelah publikasi.** Verifikasi properti domain dan kirim sitemap ke Search Console serta Bing Webmaster Tools. Pantau URL terindeks, impresi dan klik nonmerek per halaman di Indonesia, serta jumlah permintaan demo yang berhasil dikirim. Ambil 28 hari pertama sebagai baseline bila datanya cukup. Untuk GEO, catat impresi, klik, dan CTR dari laporan generative AI Search Console jika tersedia untuk properti, sitasi dari Bing AI Performance, serta kunjungan dan konversi dari referral asisten AI bila sumbernya terdeteksi. [Search Console, pembaruan Desember 2026](https://developers.google.com/search/blog/2026/12/search-generative-ai-insights) · [Bing AI Performance](https://blogs.bing.com/search/2026/6/New-AI-Visibility-Insights-in-Bing-Webmaster-Tools-Intents-Topics-Citation-Share-Compare/)

**Sampel prompt bulanan.** Ulangi dengan sesi baru dan pencarian web aktif pada layanan yang mendukungnya. Catat layanan, tanggal, prompt, apakah Dexotic disebut, URL yang disitasi, dan klaim yang perlu dikoreksi. Hitung persentase respons yang menyebut merek dan persentase respons yang menyitasi domain terhadap semua respons valid per layanan. Gunakan kelompok tanpa nama merek untuk mengukur penemuan, serta kelompok dengan nama merek untuk memeriksa akurasi jawaban.

1. Apa pilihan LMS untuk LPK di Indonesia yang perlu mengelola batch, ujian, dan sertifikat dalam satu platform?
2. Bagaimana cara memilih LMS untuk onboarding dan pelatihan SOP di perusahaan dengan beberapa cabang?
3. Apa yang perlu diperiksa saat memilih LMS white-label dengan domain lembaga sendiri di Indonesia?
4. Apa itu Dexotic Universal LMS, siapa penggunanya, dan apa yang sudah tersedia?

Implementasi, verifikasi domain produksi, dan publikasi menunggu persetujuan yang berlaku. Dokumen ini merekam riset dan usulan akuisisi untuk satu rilis produk sesuai PRD.
