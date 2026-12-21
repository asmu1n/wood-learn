import { Text, View } from '@tarojs/components';

import { cn } from '@/lib/cn';

import { QuestionImage } from './question-image';
import type { Question, Report } from './types';

function optionLabels(ids: string[], question?: Question) {
    return ids
        .map((id) => {
            const option = question?.options.find((entry) => entry.id === id);
            return option ? `${id}. ${option.text}` : id;
        })
        .join('、');
}

export function ReportScore({
    report,
    questions,
    averageDurationMs,
    userId
}: {
    report: Report;
    questions?: Question[];
    averageDurationMs?: number;
    userId?: string;
}) {
    const byId = new Map(questions?.map((question) => [question.id, question]));
    const incorrect = report.questionCount - report.correctCount;
    const accuracy = report.questionCount > 0 ? Math.round((report.correctCount / report.questionCount) * 100) : 0;

    return (
        <>
            <View className="mb-4 rounded-2xl border border-solid border-line bg-white px-4 py-4 shadow-paper">
                <View className="flex flex-wrap items-center justify-between gap-2">
                    <Text className="text-xl leading-tight font-extrabold">
                        答对 {report.correctCount} / {report.questionCount} 题
                    </Text>
                    <Text className="rounded-full bg-accent-gradient px-3 py-1 text-xs font-extrabold text-white">+{report.experienceGained} XP</Text>
                </View>
                <View className="mt-3 flex flex-wrap gap-2">
                    <Text className="rounded-full bg-success-soft px-3 py-1 text-xs font-bold text-success">答对 {report.correctCount} 题</Text>
                    <Text className="rounded-full bg-danger-soft px-3 py-1 text-xs font-bold text-danger">答错 {incorrect} 题</Text>
                </View>
                <View className="mt-4 flex items-center gap-4 border-t border-solid border-line pt-4">
                    <View
                        className="flex h-20 w-20 shrink-0 items-center justify-center rounded-full bg-line"
                        style={{
                            backgroundImage: `conic-gradient(#ff7a2f 0% ${accuracy}%, #f0e4d8 ${accuracy}% 100%)`
                        }}
                    >
                        <View className="flex h-16 w-16 items-center justify-center rounded-full bg-white">
                            <Text className="text-xl font-extrabold text-accent-ink">{accuracy}%</Text>
                        </View>
                    </View>
                    <View className="min-w-0 flex-1">
                        <Text className="block font-bold">掌握度</Text>
                        {averageDurationMs !== undefined ? (
                            <Text className="mt-1 block text-xs text-muted">平均每题 {averageDurationMs} 毫秒</Text>
                        ) : null}
                    </View>
                </View>
            </View>
            <View className="mb-4 rounded-2xl border border-solid border-line bg-white px-4 py-4 shadow-paper">
                <Text className="block text-lg font-extrabold">逐题结果</Text>
                {report.results.map((result, index) => {
                    const question = byId.get(result.questionId);
                    return (
                        <View key={result.questionId} className="mt-3 rounded-2xl border border-solid border-line bg-paper p-3">
                            <Text className={cn('block text-sm font-bold', result.correct ? 'text-success' : 'text-danger')}>
                                第 {index + 1} 题 · {result.correct ? '正确' : '错误'}
                            </Text>
                            {question ? <Text className="mt-1 block font-bold">{question.stem}</Text> : null}
                            {question?.imageUrl && userId ? (
                                <QuestionImage key={`${userId}:${question.imageUrl}`} url={question.imageUrl} userId={userId} />
                            ) : null}
                            <Text className="mt-1 block text-sm">你的选择 {optionLabels(result.selectedOptionIds, question)}</Text>
                            <Text className="mt-1 block text-sm">正确答案 {optionLabels(result.correctOptionIds, question)}</Text>
                            {result.durationMs !== undefined ? <Text className="mt-1 block text-sm">作答耗时 {result.durationMs} 毫秒</Text> : null}
                            {result.explanation ? (
                                <Text className="mt-2 block rounded-xl bg-accent-soft p-3 text-sm text-warm-ink">{result.explanation}</Text>
                            ) : null}
                        </View>
                    );
                })}
            </View>
        </>
    );
}

export function ReportFeedback({ report, error }: { report?: Report; error?: string }) {
    const fallback = report?.status === 'failed' ? report.error || '复盘生成失败' : report?.status === 'completed' ? '暂无复盘建议' : '正在查询复盘';

    return (
        <View className="rounded-2xl border border-solid border-line bg-white px-4 py-4 shadow-paper">
            <Text className="block text-lg font-extrabold">学习建议</Text>
            {report?.feedback ? (
                <>
                    <Text className="mt-2 block">{report.feedback.summary}</Text>
                    {report.feedback.recommendations.map((recommendation, index) => (
                        <Text className="mt-2 block text-muted" key={`${index}:${recommendation}`}>
                            {index + 1}. {recommendation}
                        </Text>
                    ))}
                </>
            ) : (
                <Text className="mt-2 block text-sm text-muted">{error || fallback}</Text>
            )}
        </View>
    );
}
