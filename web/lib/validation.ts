export type FieldErrors<K extends string> = Partial<Record<K, string>>;

const emailPattern = /^[^\s@]+@[^\s@]+$/;
const minPasswordLength = 8;
const maxPasswordBytes = 72;
const maxNameLength = 100;

export type RegisterFields = { name: string; email: string; password: string };

export function validateRegister(input: RegisterFields): FieldErrors<keyof RegisterFields> {
  const errors: FieldErrors<keyof RegisterFields> = {};

  const name = input.name.trim();
  if (!name) {
    errors.name = "Nama wajib diisi.";
  } else if ([...name].length > maxNameLength) {
    errors.name = `Nama maksimal ${maxNameLength} karakter.`;
  }

  const email = input.email.trim();
  if (!email) {
    errors.email = "Email wajib diisi.";
  } else if (!emailPattern.test(email)) {
    errors.email = "Format email tidak valid.";
  }

  if ([...input.password].length < minPasswordLength) {
    errors.password = `Password minimal ${minPasswordLength} karakter.`;
  } else if (new TextEncoder().encode(input.password).length > maxPasswordBytes) {
    errors.password = "Password terlalu panjang.";
  }

  return errors;
}
