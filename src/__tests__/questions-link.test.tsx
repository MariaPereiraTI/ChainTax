import { fireEvent, render, screen } from '@testing-library/react-native';
import { router } from 'expo-router';

import { QuestionsLink } from '@/components/questions-link';

jest.mock('expo-router', () => ({ router: { push: jest.fn() } }));

test('says nothing when the wallet has no receipt', async () => {
  await render(<QuestionsLink address="abc" receiptCount={0} />);

  expect(screen.toJSON()).toBeNull();
});

test('counts the receipts and opens the questions of the wallet', async () => {
  await render(<QuestionsLink address="abc" receiptCount={2} />);

  expect(screen.getByText(/2 receipts may have cost nothing/)).toBeOnTheScreen();
  fireEvent.press(screen.getByRole('button', { name: 'Answer questions about 2 receipts' }));
  expect(router.push).toHaveBeenCalledWith({ pathname: '/questions/[address]', params: { address: 'abc' } });
});
