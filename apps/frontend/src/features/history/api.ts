import { withSession } from '@/features/auth/session';
import type { Quiz, Report, TaskStatus } from '@/features/quiz/types';
import { request } from '@/lib/api/client';

interface HistoryItem {
    submissionId: string;
    quizId: string;
    title: string;
    correctCount: number;
    questionCount: number;
    experienceGained: number;
    reportStatus: TaskStatus;
    createdAt: string;
}

export interface HistoryPage {
    items: HistoryItem[];
    total: number;
    page: number;
    pageSize: number;
}

export interface HistoryDetail {
    topic: string;
    quiz: Quiz;
    report: Report;
    averageDurationMs?: number;
}

export function getHistory(userId: string, page: number) {
    return withSession(({ token }) => request<HistoryPage>(`/api/quizzes/submissions?page=${page}&pageSize=10`, { token }), userId);
}

export function getHistoryDetail(submissionId: string) {
    return withSession(async ({ token, userId }) => ({
        ...(await request<HistoryDetail>(`/api/quizzes/submissions/${encodeURIComponent(submissionId)}`, { token })),
        userId
    }));
}
