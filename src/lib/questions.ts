import type { AnswerValue, LedgerRecord, WalletEvent, WalletTransaction } from '@/api/types';

/** A receipt an answer is about: what came in, when, and the transaction it belongs to. */
export interface ReceiptSubject {
  event: WalletEvent;
  transaction: WalletTransaction;
}

/** Every receipt that enters the totals, by event id. These are the ones the API asks about. */
export function receiptsByEventId(transactions: WalletTransaction[]): Map<string, ReceiptSubject> {
  const receipts = new Map<string, ReceiptSubject>();
  for (const transaction of transactions) {
    if (transaction.kind !== 'receipt') {
      continue;
    }
    for (const event of transaction.events) {
      if (event.direction === 'in' && event.in_totals) {
        receipts.set(event.id, { event, transaction });
      }
    }
  }
  return receipts;
}

const ANSWER_VALUES: readonly AnswerValue[] = ['market_value', 'no_cost', 'dont_know'];

/** The newest answer of each event in the chain: a later answer replaces an earlier one. */
export function currentAnswers(records: LedgerRecord[]): Map<string, AnswerValue> {
  const answers = new Map<string, AnswerValue>();
  for (const record of records) {
    if (record.type !== 'answer') {
      continue;
    }
    const { event_id: eventId, value } = record.payload;
    if (typeof eventId === 'string' && ANSWER_VALUES.includes(value as AnswerValue)) {
      answers.set(eventId, value as AnswerValue);
    }
  }
  return answers;
}

export const ANSWER_LABEL: Record<AnswerValue, string> = {
  market_value: 'I paid for it or earned it',
  no_cost: 'It was free: an airdrop or a gift',
  dont_know: "I don't know",
};

/** Events that enter the totals in the transactions loaded so far. */
export function countEventsInTotals(transactions: WalletTransaction[]): number {
  return transactions.reduce((count, transaction) => count + transaction.events.filter((event) => event.in_totals).length, 0);
}
