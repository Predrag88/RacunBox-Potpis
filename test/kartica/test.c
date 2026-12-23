#include "lazna.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
// Upotreba: test KLJUC.pem SERT.der BLOK IZLAZ; BLOK je 256 bajtova.
int main(int argc, char **argv) {
	assert(argc == 5);
	rb_key keys[RB_MAX_KEYS];
	uint8_t block[256], sig[256];
	FILE *f = fopen(argv[3], "rb");
	assert(fread(block, 1, 256, f) == 256);
	fclose(f);
	lazna_napravi(argv[1], argv[2]);
	assert(rb_load(lazna_send, 0, keys) == -1); // aplet nije izabran
	for (lazna_delovi = 0; lazna_delovi < 2; lazna_delovi++) {
		lazna_reset();
		lazna_provere = lazna_pogresno = 0;
		assert(rb_select(lazna_send, 0));
		assert(rb_load(lazna_send, 0, keys) == 1 && keys[0].key[0] == 0x60 && keys[0].key[1] == 0x05);
		assert(rb_sign(lazna_send, 0, keys[0].key, block, sig) == 0x6982); // bez PIN-a nema potpisa
		const char *bad[] = {"", "123", "123456789", "12a4", "12 4", "ščćž", 0};
		for (int i = 0; i < 7; i++) assert(rb_verify(lazna_send, 0, bad[i]) == 0);
		assert(lazna_provere == 0); // ništa od toga nije poslato kartici
		assert(rb_verify(lazna_send, 0, "9999") == 0x63C2 && lazna_provere == 1);
		assert(rb_verify(lazna_send, 0, "1234") == 0x9000 && lazna_provere == 2);
		assert(rb_sign(lazna_send, 0, keys[0].key, block, sig) == 0x9000);
		if (lazna_delovi == 0) rb_free(keys, 1);
	}
	f = fopen(argv[4], "wb");
	fwrite(sig, 1, 256, f);
	fclose(f);
	f = fopen("/tmp/cert-sa-kartice.der", "wb");
	fwrite(keys[0].cert, 1, keys[0].cert_len, f);
	fclose(f);
	rb_free(keys, 1);
	puts("kartica: sve provere prolaze");
}
