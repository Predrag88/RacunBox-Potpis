// Rad sa sertifikatima na ličnoj karti (PKCS#15 aplet). Raspored fajlova i komande
// su isti kao u srb-id-pkcs11 (Unlicense). Bez zavisnosti od macOS-a, pa se
// proverava na simuliranoj kartici: test/kartica.
#pragma once
#include <stddef.h>
#include <stdint.h>

#define RB_MAX_KEYS 8

// Šalje komandu kartici. *out_len je na ulazu veličina bafera, a na izlazu
// dužina odgovora bez statusa. Vraća status (npr. 0x9000) ili 0 ako veza ne radi.
typedef uint16_t (*rb_send)(void *ctx, const uint8_t *cmd, size_t cmd_len, uint8_t *out, size_t *out_len);

typedef struct {
	uint8_t key[2]; // fajl privatnog ključa
	uint8_t *cert;  // DER, oslobađa ga rb_free
	size_t cert_len;
} rb_key;

int rb_select(rb_send send, void *ctx);                 // 1 ako kartica ima aplet
int rb_load(rb_send send, void *ctx, rb_key *keys);     // broj sertifikata sa ključem, ili -1
void rb_free(rb_key *keys, int count);
int rb_pin_ok(const char *pin);                         // 4 do 8 cifara
uint16_t rb_verify(rb_send send, void *ctx, const char *pin); // status; 0 ako ništa nije poslato
// Potpis bloka od 256 bajtova koji je sistem već dopunio. Vraća status.
uint16_t rb_sign(rb_send send, void *ctx, const uint8_t key[2], const uint8_t block[256], uint8_t sig[256]);
