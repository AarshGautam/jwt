import nacl from 'tweetnacl';

// ---------- SHA-256 (matches Go crypto/sha256) ----------

export async function sha256Hex(data: string | Uint8Array): Promise<string> {
  const bytes = typeof data === 'string' ? new TextEncoder().encode(data) : data;
  const buf = await crypto.subtle.digest('SHA-256', bytes);
  const arr = new Uint8Array(buf);
  return Array.from(arr, (b) => b.toString(16).padStart(2, '0')).join('');
}

// ---------- Ed25519 (matches Go ed25519) ----------

// secretKeyHex: 128 hex chars = 64 bytes (seed[32] || publicKey[32]), same format as Go ed25519.PrivateKey
export function decodePrivateKeyHex(secretKeyHex: string): Uint8Array {
  const bytes = hexToBytes(secretKeyHex);
  if (bytes.length !== 64) {
    throw new Error(`Invalid ed25519 private key length: ${bytes.length} (expected 64 bytes / 128 hex chars)`);
  }
  return bytes;
}

export function decodePublicKeyHex(publicKeyHex: string): Uint8Array {
  const bytes = hexToBytes(publicKeyHex);
  if (bytes.length !== 32) {
    throw new Error(`Invalid ed25519 public key length: ${bytes.length} (expected 32 bytes / 64 hex chars)`);
  }
  return bytes;
}

export function bytesToHex(bytes: Uint8Array): string {
  return Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
}

function hexToBytes(hex: string): Uint8Array {
  if (hex.length % 2 !== 0) throw new Error('Invalid hex string');
  const bytes = new Uint8Array(hex.length / 2);
  for (let i = 0; i < hex.length; i += 2) {
    bytes[i / 2] = parseInt(hex.slice(i, i + 2), 16);
  }
  return bytes;
}

// ---------- Transaction hashing (matches Go Transaction.Hash) ----------

// Canonical field order must match Go's json.Marshal struct declaration order:
// id, type, property_id, sender, recipient, quantity, nonce, timestamp, payload
export interface TxHashInput {
  id: string;
  type: string;
  property_id: string;
  sender: string;
  recipient: string;
  quantity: number;
  nonce: number;
  timestamp: number;
  payload?: Uint8Array | null;
}

export async function transactionHash(input: TxHashInput): Promise<string> {
  const obj: Record<string, unknown> = {
    id: input.id,
    type: input.type,
    property_id: input.property_id,
    sender: input.sender,
    recipient: input.recipient,
    quantity: input.quantity,
    nonce: input.nonce,
    timestamp: input.timestamp,
    payload: input.payload ?? null,
  };
  // JSON.stringify preserves insertion order; construct in Go struct order.
  const canonical = JSON.stringify(obj);
  return sha256Hex(canonical);
}

// Sign a transaction hash (hex string) with an Ed25519 private key.
// Returns hex-encoded 64-byte signature.
export async function signTransactionHash(
  hashHex: string,
  secretKeyHex: string
): Promise<string> {
  const secretKey = decodePrivateKeyHex(secretKeyHex);
  const msg = new TextEncoder().encode(hashHex); // Go signs []byte(tx.Hash()) = bytes of hex string
  const sig = nacl.sign.detached(msg, secretKey);
  return bytesToHex(sig);
}

// Verify a signature (client-side helper).
export function verifyTransactionHash(
  hashHex: string,
  signatureHex: string,
  publicKeyHex: string
): boolean {
  const msg = new TextEncoder().encode(hashHex);
  const sig = hexToBytes(signatureHex);
  if (sig.length !== 64) return false;
  const pub = decodePublicKeyHex(publicKeyHex);
  return nacl.sign.detached.verify(msg, sig, pub);
}
