import { currentUserId, withSession } from '@/features/auth/session';
import { download, request } from '@/lib/api/client';

import type { FrozenAttempt, QuizRequest, QuizTask, Report, Score } from './types';

let recentScore: { userId: string; value: Score } | undefined;

export function createQuizTask(input: QuizRequest, userId?: string) {
    return withSession(({ token }) => request<{ taskId: string }>('/api/quizzes/tasks', { method: 'POST', token, data: { ...input } }), userId);
}

export function getQuizTask(taskId: string) {
    return withSession(({ token, userId }) =>
        request<QuizTask>(`/api/quizzes/tasks/${encodeURIComponent(taskId)}`, { token }).then((task) => ({ ...task, userId }))
    );
}

export async function submitQuiz(quizId: string, userId: string, attempt: FrozenAttempt) {
    const value = await withSession(
        ({ token }) =>
            request<Score>(`/api/quizzes/${encodeURIComponent(quizId)}/submissions`, {
                method: 'POST',
                token,
                data: { answers: attempt.answers },
                headers: { 'Idempotency-Key': attempt.key }
            }),
        userId
    );
    recentScore = { userId, value };
    return value;
}

export function getRecentScore(submissionId: string): Score | undefined {
    if (recentScore?.userId === currentUserId() && recentScore?.value.submissionId === submissionId) {
        return recentScore.value;
    }
}

export function getReport(submissionId: string, userId?: string) {
    return withSession(({ token }) => request<Report>(`/api/quizzes/submissions/${encodeURIComponent(submissionId)}/report`, { token }), userId);
}

export function downloadQuizImage(path: string, userId: string) {
    if (!/^\/api\/quizzes\/[a-f0-9-]+\/images\/[A-Za-z0-9_-]+$/i.test(path)) {
        throw new Error('配图地址无效');
    }
    return withSession(({ token }) => download(path as `/api/quizzes/${string}/images/${string}`, { token }), userId);
}
