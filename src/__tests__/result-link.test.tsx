import { fireEvent, render, screen } from '@testing-library/react-native';
import { router } from 'expo-router';

import { ResultLink } from '@/components/result-link';

jest.mock('expo-router', () => ({ router: { push: jest.fn() } }));

test('says nothing when nothing in the wallet enters the totals', async () => {
  await render(<ResultLink address="abc" eventCount={0} />);

  expect(screen.toJSON()).toBeNull();
});

test('opens the result of the wallet', async () => {
  await render(<ResultLink address="abc" eventCount={3} />);

  fireEvent.press(screen.getByRole('button', { name: 'See the result of this wallet' }));
  expect(router.push).toHaveBeenCalledWith({ pathname: '/result/[address]', params: { address: 'abc' } });
});
