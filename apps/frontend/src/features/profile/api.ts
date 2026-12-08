import Taro from '@tarojs/taro';

import { withSession } from '@/features/auth/session';
import { request } from '@/lib/api/client';

export interface Profile {
    id: string;
    nickname: string;
    avatarUrl: string;
    totalXp: number;
    submissionCount: number;
    correctCount: number;
    questionCount: number;
    averageAccuracy: number;
}

export type ProfilePatch = Partial<Pick<Profile, 'nickname' | 'avatarUrl'>>;

export function getProfile() {
    return withSession(({ token }) => request<Profile>('/api/me', { token }));
}

export function updateProfile(userId: string, patch: ProfilePatch) {
    const method = Taro.getEnv() === Taro.ENV_TYPE.WEAPP ? 'POST' : 'PATCH';
    return withSession(({ token }) => request<Profile>('/api/me', { method, token, data: patch }), userId);
}
