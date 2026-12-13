import { fireEvent, render, screen, waitFor } from '@testing-library/react-native';
import { isAvailableAsync, shareAsync } from 'expo-sharing';

import { ApiRequestError } from '@/api/errors';
import { ExportButton } from '@/components/export-button';
import { exportAccountantPackage } from '@/lib/export-package';

jest.mock('expo-sharing', () => ({ isAvailableAsync: jest.fn(), shareAsync: jest.fn() }));
jest.mock('@/lib/export-package', () => ({ exportAccountantPackage: jest.fn() }));

const build = jest.mocked(exportAccountantPackage);

beforeEach(() => {
  jest.resetAllMocks();
  jest.mocked(isAvailableAsync).mockResolvedValue(true);
  build.mockResolvedValue({ uri: 'file:///cache/chaintax-export.zip', bytes: 10 });
});

const press = () => fireEvent.press(screen.getByRole('button', { name: /Export for your accountant/ }));

test('says what is inside and names the method the package is counted by', async () => {
  await render(<ExportButton address="abc" method="average_cost" />);

  expect(screen.getByText(/counted by Average cost/)).toBeOnTheScreen();
  expect(screen.getByText('CSV files')).toBeOnTheScreen();
  expect(screen.getByText('Stored responses')).toBeOnTheScreen();
});

test('builds the package for the method on screen and hands it to the share sheet', async () => {
  await render(<ExportButton address="abc" method="fifo" />);

  await press();

  await waitFor(() => expect(shareAsync).toHaveBeenCalled());
  expect(build).toHaveBeenCalledWith('abc', 'fifo', expect.any(AbortSignal), expect.any(Function));
  expect(shareAsync).toHaveBeenCalledWith('file:///cache/chaintax-export.zip', expect.objectContaining({ mimeType: 'application/zip' }));
});

test('tells the person the package was handed over, and offers to share it again', async () => {
  await render(<ExportButton address="abc" method="fifo" />);

  await press();

  expect(await screen.findByText('Share it again')).toBeOnTheScreen();
  expect(screen.getByText(/handed to the share sheet/)).toBeOnTheScreen();
});

test('says so when the API cannot be reached, and shares nothing', async () => {
  build.mockRejectedValue(new ApiRequestError('network', 'offline'));
  await render(<ExportButton address="abc" method="fifo" />);

  await press();

  expect(await screen.findByRole('alert')).toHaveTextContent(/Could not reach ChainTax/);
  expect(shareAsync).not.toHaveBeenCalled();
});

test('says so when the device cannot share files', async () => {
  jest.mocked(isAvailableAsync).mockResolvedValue(false);
  await render(<ExportButton address="abc" method="fifo" />);

  await press();

  expect(await screen.findByRole('alert')).toHaveTextContent(/cannot share files/);
  expect(shareAsync).not.toHaveBeenCalled();
});
