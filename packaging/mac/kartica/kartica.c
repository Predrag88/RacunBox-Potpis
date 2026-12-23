#include "kartica.h"
#include <stdlib.h>
#include <string.h>
#include <zlib.h>

#define MAX_FILE 16384
#define MAX_CERT 65536

static void wipe(void *p, size_t n) {
	volatile uint8_t *b = p;
	while (n--) *b++ = 0;
}

// transmit prihvata i kartice koje odgovor daju u delovima (61xx).
static uint16_t transmit(rb_send send, void *ctx, const uint8_t *cmd, size_t cmd_len, uint8_t *out, size_t *out_len) {
	size_t room = *out_len, used = room;
	uint16_t sw = send(ctx, cmd, cmd_len, out, &used);
	while (sw >> 8 == 0x61 && used < room) {
		uint8_t more[] = {0x00, 0xC0, 0x00, 0x00, (uint8_t)sw};
		size_t part = room - used;
		sw = send(ctx, more, sizeof more, out + used, &part);
		used += part;
		if (part == 0) break;
	}
	*out_len = used;
	return sw;
}

int rb_select(rb_send send, void *ctx) {
	static const uint8_t cmd[] = {0x00, 0xA4, 0x04, 0x00, 0x0C, 0xA0, 0x00, 0x00, 0x00, 0x63, 'P', 'K', 'C', 'S', '-', '1', '5', 0xFF};
	uint8_t out[258];
	size_t n = sizeof out;
	return transmit(send, ctx, cmd, sizeof cmd, out, &n) == 0x9000;
}

// read_file vraća novi bafer ili NULL.
static uint8_t *read_file(rb_send send, void *ctx, uint8_t hi, uint8_t lo, size_t *len) {
	uint8_t select[] = {0x00, 0xA4, 0x00, 0x00, 0x02, hi, lo, 0xFF}, out[258];
	size_t n = sizeof out;
	if (transmit(send, ctx, select, sizeof select, out, &n) != 0x9000 || n < 4) return NULL;
	size_t size = (size_t)out[2] << 8 | out[3], done = 0;
	if (size == 0 || size > MAX_FILE) return NULL;
	uint8_t *data = malloc(size);
	while (data && done < size) {
		size_t want = size - done < 0xFF ? size - done : 0xFF;
		uint8_t read[] = {0x00, 0xB0, (uint8_t)(done >> 8), (uint8_t)done, (uint8_t)want};
		n = sizeof out;
		if (transmit(send, ctx, read, sizeof read, out, &n) != 0x9000 || n == 0 || n > size - done) {
			free(data);
			return NULL;
		}
		memcpy(data + done, out, n);
		done += n;
	}
	*len = size;
	return data;
}

// inflate_cert: posle 6 bajtova zaglavlja sledi zlib.
static uint8_t *inflate_cert(const uint8_t *in, size_t in_len, size_t *out_len) {
	if (in_len < 8) return NULL;
	uint8_t *out = malloc(MAX_CERT);
	uLongf n = MAX_CERT;
	if (out && uncompress(out, &n, in + 6, in_len - 6) == Z_OK) {
		*out_len = n;
		return out;
	}
	free(out);
	return NULL;
}

int rb_load(rb_send send, void *ctx, rb_key *keys) {
	struct { uint8_t id[20], file[2]; } certs[RB_MAX_KEYS], pubs[RB_MAX_KEYS];
	int cert_count = 0, pub_count = 0, count = 0;
	size_t len;
	uint8_t *index = read_file(send, ctx, 0x8F, 0xFF, &len);
	if (!index) return -1;
	size_t entries = len < 2 ? 0 : index[0] | (size_t)index[1] << 8;
	if (2 + 2 * entries > len) entries = 0;
	for (size_t i = 0; i < entries; i++) {
		uint8_t *meta = read_file(send, ctx, index[3 + 2 * i], index[2 + 2 * i], &len);
		if (!meta) continue;
		// vrsta, fajl, dužina naziva, naziv, dužina oznake (20), oznaka
		size_t id = len > 3 ? 4 + (size_t)meta[3] : len;
		if (id < len && meta[id] == 20 && id + 21 <= len) {
			if (meta[0] == 1 && cert_count < RB_MAX_KEYS) {
				memcpy(certs[cert_count].id, meta + id + 1, 20);
				memcpy(certs[cert_count++].file, meta + 1, 2);
			} else if (meta[0] == 2 && pub_count < RB_MAX_KEYS) {
				memcpy(pubs[pub_count].id, meta + id + 1, 20);
				memcpy(pubs[pub_count++].file, meta + 1, 2);
			}
		}
		free(meta);
	}
	free(index);
	for (int c = 0; c < cert_count; c++) {
		for (int p = 0; p < pub_count; p++) {
			if (memcmp(certs[c].id, pubs[p].id, 20)) continue;
			size_t pub_len, packed_len;
			uint8_t *pub = read_file(send, ctx, pubs[p].file[0], pubs[p].file[1], &pub_len);
			uint8_t *packed = pub ? read_file(send, ctx, certs[c].file[0], certs[c].file[1], &packed_len) : NULL;
			// samo RSA od 2048 bita
			if (packed && pub_len >= 7 && pub[0] == 0 && pub[1] == 5 && pub[5] == 1 && pub[6] == 0) {
				memcpy(keys[count].key, pub + 3, 2);
				keys[count].cert = inflate_cert(packed, packed_len, &keys[count].cert_len);
				if (keys[count].cert) count++;
			}
			free(pub);
			free(packed);
			break;
		}
	}
	return count;
}

void rb_free(rb_key *keys, int count) {
	for (int i = 0; i < count; i++) free(keys[i].cert);
}

int rb_pin_ok(const char *pin) {
	size_t n = pin ? strlen(pin) : 0;
	return n >= 4 && n <= 8 && strspn(pin, "0123456789") == n;
}

uint16_t rb_verify(rb_send send, void *ctx, const char *pin) {
	uint8_t cmd[13] = {0x00, 0x20, 0x00, 0x80, 0x08}, out[258];
	size_t n = sizeof out;
	if (!rb_pin_ok(pin)) return 0; // kartica broji pogrešne pokušaje
	memcpy(cmd + 5, pin, strlen(pin));
	uint16_t sw = send(ctx, cmd, sizeof cmd, out, &n);
	wipe(cmd, sizeof cmd);
	return sw;
}

uint16_t rb_sign(rb_send send, void *ctx, const uint8_t key[2], const uint8_t block[256], uint8_t sig[256]) {
	uint8_t env[] = {0x00, 0x22, 0x41, 0xB6, 0x07, 0x80, 0x01, 0x00, 0x84, 0x02, key[0], key[1]};
	uint8_t cmd[261] = {0x00, 0x2A, 0x9E, block[0], 0xFF}, out[258]; // prvi bajt bloka ide u P2
	size_t n = sizeof out;
	uint16_t sw = transmit(send, ctx, env, sizeof env, out, &n);
	if (sw != 0x9000) return sw;
	memcpy(cmd + 5, block + 1, 255);
	n = sizeof out;
	sw = transmit(send, ctx, cmd, sizeof cmd, out, &n);
	if (sw == 0x9000 && n != 256) return 0;
	if (sw == 0x9000) memcpy(sig, out, 256);
	return sw;
}
