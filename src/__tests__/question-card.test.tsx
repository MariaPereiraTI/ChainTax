import { fireEvent, render, screen } from '@testing-library/react-native';

import { sampleWalletEvents } from '@/api/sample-data';
import { QuestionCard } from '@/components/question-card';
import type { QuestionItem } from '@/hooks/use-questions';

const [transaction] = sampleWalletEvents('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v').transactions;
const event = { ...transaction.events[0], id: 'sig:0', direction: 'in' as const };
const item: QuestionItem = {
  question: { id: 'q:sig:0', event_id: 'sig:0', asset: 'SOL', hypotheses: ['market_value', 'no_cost'], state: 'open', voi: null },
  receipt: { event, transaction },
  answer: null,
};

test('offers the three answers and sends the one that is pressed', async () => {
  const onAnswer = jest.fn();
  await render(<QuestionCard item={item} saving={false} busy={false} onAnswer={onAnswer} />);

  fireEvent.press(screen.getByText('It was free: an airdrop or a gift'));

  expect(onAnswer).toHaveBeenCalledWith('sig:0', 'no_cost');
  expect(screen.getByText('I paid for it or earned it')).toBeOnTheScreen();
  expect(screen.getByText("I don't know")).toBeOnTheScreen();
});

test('marks the current answer and explains that "I don\'t know" keeps the question open', async () => {
  await render(<QuestionCard item={{ ...item, answer: 'dont_know' }} saving={false} busy={false} onAnswer={jest.fn()} />);

  expect(screen.getByRole('button', { name: "I don't know", selected: true })).toBeOnTheScreen();
  expect(screen.getByText(/The question stays open/)).toBeOnTheScreen();
});

test('does not accept another answer while one is being sealed', async () => {
  const onAnswer = jest.fn();
  await render(<QuestionCard item={item} saving busy onAnswer={onAnswer} />);

  fireEvent.press(screen.getByText('I paid for it or earned it'));

  expect(onAnswer).not.toHaveBeenCalled();
  expect(screen.getByText('Sealing your answer…')).toBeOnTheScreen();
});

test('says how much an unanswered question narrows the range, as the API measured it', async () => {
  const withVoi = { ...item, question: { ...item.question, voi: '10.000000' } };
  await render(<QuestionCard item={withVoi} saving={false} busy={false} onAnswer={jest.fn()} />);

  expect(screen.getByText('Answering narrows the range by at least $10.00, whatever you answer.')).toBeOnTheScreen();
});

test('says nothing about narrowing when there is no value or an answer already', async () => {
  const { rerender } = await render(<QuestionCard item={item} saving={false} busy={false} onAnswer={jest.fn()} />);
  expect(screen.queryByText(/narrow/)).toBeNull();

  const answered = { ...item, answer: 'no_cost' as const, question: { ...item.question, voi: '10.000000' } };
  await rerender(<QuestionCard item={answered} saving={false} busy={false} onAnswer={jest.fn()} />);
  expect(screen.queryByText(/narrow/)).toBeNull();
});

test('says so when answering would not narrow the range', async () => {
  const zero = { ...item, question: { ...item.question, voi: '0.000000' } };
  await render(<QuestionCard item={zero} saving={false} busy={false} onAnswer={jest.fn()} />);

  expect(screen.getByText('Answering does not narrow the range today.')).toBeOnTheScreen();
});
