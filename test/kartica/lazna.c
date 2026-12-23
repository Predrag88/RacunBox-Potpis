#include "lazna.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <zlib.h>

int lazna_provere, lazna_pogresno, lazna_delovi;
static struct { uint16_t id; uint8_t *data; size_t len; } files[16];
static int file_count, open_file = -1, selected, verified, env;
static char key_path[1024];
static uint8_t rest[256];
static size_t rest_len;

static void add(uint16_t id, const void *data, size_t len) {
	files[file_count].id = id;
	files[file_count].data = memcpy(malloc(len), data, len);
	files[file_count++].len = len;
}

void lazna_reset(void) { selected = verified = env = 0; open_file = -1; }

void lazna_napravi(const char *key_pem, const char *cert_der) {
	uint8_t cert[8192], packed[8192] = {1, 2, 3, 4, 5, 6};
	FILE *f = fopen(cert_der, "rb");
	size_t n = fread(cert, 1, sizeof cert, f);
	fclose(f);
	uLongf zn = sizeof packed - 6;
	compress(packed + 6, &zn, cert, n);
	snprintf(key_path, sizeof key_path, "%s", key_pem);
	uint8_t id[20], pub[7 + 256 + 5] = {0x00, 0x05, 0x01, 0x60, 0x05, 0x01, 0x00};
	memset(id, 0x42, sizeof id);
	uint8_t meta1[4 + 4 + 1 + 20] = {1, 0x71, 0x10, 4, 'A', 'u', 't', 'h', 20}, meta2[5 + 20] = {2, 0x60, 0x04, 0, 20};
	memcpy(meta1 + 9, id, 20);
	memcpy(meta2 + 5, id, 20);
	uint8_t broken[] = {1, 0x71}, index[] = {4, 0, 0x02, 0x71, 0x03, 0x71, 0x04, 0x71, 0x05, 0x71};
	add(0x8FFF, index, sizeof index);
	add(0x7102, meta1, sizeof meta1);
	add(0x7103, broken, sizeof broken); // neispravan zapis ne sme da smeta; 7105 ne postoji
	add(0x7104, meta2, sizeof meta2);
	add(0x7110, packed, 6 + zn);
	add(0x6004, pub, sizeof pub);
}

static uint16_t reply(const uint8_t *data, size_t n, uint8_t *out, size_t *out_len) {
	if (lazna_delovi && n > 100) {
		memcpy(rest, data + 100, rest_len = n - 100);
		n = 100;
	}
	memcpy(out, data, n);
	*out_len = n;
	return n == 100 && rest_len ? 0x6100 | (uint8_t)rest_len : 0x9000;
}

uint16_t lazna_send(void *ctx, const uint8_t *c, size_t n, uint8_t *out, size_t *out_len) {
	(void)ctx;
	size_t room = *out_len;
	*out_len = 0;
	if (c[1] == 0xC0) {
		size_t r = rest_len;
		if (room < r) return 0;
		rest_len = 0;
		memcpy(out, rest, *out_len = r);
		return 0x9000;
	}
	if (room < 256) return 0;
	if (c[1] == 0xA4 && c[2] == 4) {
		selected = n == 18 && !memcmp(c + 5, "\xA0\0\0\0\x63PKCS-15", 12);
		verified = env = 0;
		return selected ? 0x9000 : 0x6A82;
	}
	if (!selected) return 0x6985;
	if (c[1] == 0xA4) {
		for (open_file = file_count - 1; open_file >= 0 && files[open_file].id != (c[5] << 8 | c[6]); open_file--);
		if (open_file < 0) return 0x6A82;
		uint8_t fci[10] = {c[5], c[6], files[open_file].len >> 8, files[open_file].len & 0xFF};
		return reply(fci, 10, out, out_len);
	}
	if (c[1] == 0xB0) {
		size_t off = c[2] << 8 | c[3];
		if (open_file < 0 || off + c[4] > files[open_file].len) return 0x6B00;
		return reply(files[open_file].data + off, c[4], out, out_len);
	}
	if (c[1] == 0x20) {
		lazna_provere++;
		if (n == 13 && c[3] == 0x80 && c[4] == 8 && !memcmp(c + 5, "1234\0\0\0\0", 8)) return verified = 1, 0x9000;
		return 0x63C0 | (3 - ++lazna_pogresno);
	}
	if (c[1] == 0x22) return env = n == 12 && !memcmp(c, "\0\x22\x41\xB6\x07\x80\x01\0\x84\x02\x60\x05", 12), env ? 0x9000 : 0x6A88;
	if (c[1] == 0x2A) {
		if (!verified) return 0x6982;
		if (!env || n != 261 || c[2] != 0x9E || c[4] != 0xFF) return 0x6A80;
#ifdef _WIN32 // bez openssl-a: kao potpis vraća sam blok, a test ga proverava posle
		uint8_t blok[256];
		blok[0] = c[3], memcpy(blok + 1, c + 5, 255);
		return reply(blok, 256, out, out_len);
#else
		char dir[] = "/tmp/laznaXXXXXX", cmd[4096];
		snprintf(cmd, sizeof cmd, "%s/ulaz", mkdtemp(dir));
		FILE *f = fopen(cmd, "wb");
		fputc(c[3], f), fwrite(c + 5, 1, 255, f), fclose(f);
		snprintf(cmd, sizeof cmd, "openssl pkeyutl -decrypt -inkey '%s' -pkeyopt rsa_padding_mode:none -in %s/ulaz -out %s/izlaz", key_path, dir, dir);
		uint8_t sig[256] = {0};
		if (system(cmd)) return 0x6F00;
		snprintf(cmd, sizeof cmd, "%s/izlaz", dir);
		f = fopen(cmd, "rb");
		size_t r = fread(sig, 1, 256, f);
		fclose(f);
		return r == 256 ? reply(sig, 256, out, out_len) : 0x6F01;
#endif
	}
	return 0x6D00;
}
