package main

import "errors"

// Local storage presence is not proof that GitHub accepts the credential.
func tokenStorageStatus(token string, err error) string {
	if err != nil {
		return "토큰 저장 상태: 확인 실패 · 다시 확인 필요"
	}
	if token == "" {
		return "토큰 저장 상태: 저장되지 않음"
	}
	return "토큰 저장 상태: 저장됨 (Windows 확인)"
}

// Never include the credential value in the result or error message.
func verifyCredentialState(expected, actual string, err error) error {
	if err != nil {
		return errors.New("Windows 자격 증명 재조회 실패")
	}
	if expected != actual {
		return errors.New("Windows 자격 증명 재조회 결과가 요청과 일치하지 않습니다")
	}
	return nil
}
