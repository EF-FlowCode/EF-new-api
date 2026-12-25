// eflow: 账号密码长度策略。后端 model.User.Password 为 validate:"min=8,max=20"
// （按 Unicode 字符计数）且用 bcrypt 存储，前端上限保持 20，不跟上游的 128。
export const ACCOUNT_PASSWORD_MIN_LENGTH = 8
export const ACCOUNT_PASSWORD_MAX_LENGTH = 20

// 与后端一致按 Unicode 字符计数（emoji 等算 1 个），不修改密码本身。
export function countPasswordCharacters(password: string): number {
  return [...password].length
}

export function isAccountPasswordLengthValid(password: string): boolean {
  const length = countPasswordCharacters(password)
  return (
    length >= ACCOUNT_PASSWORD_MIN_LENGTH &&
    length <= ACCOUNT_PASSWORD_MAX_LENGTH
  )
}
